package main

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/toolchain"
)

type mailerRequest struct {
	name      string
	adapter   string
	version   string
	skipTests bool
}

type mailerPlan struct {
	files        []models.File
	manual       []string
	hasOwnMailer bool
}

func newGenerateMailerCommand(shared *engine.Options) *cobra.Command {
	request := mailerRequest{version: currentVersion()}
	command := &cobra.Command{
		Use:     "mailer [name]",
		Short:   "Generate an email and the function that sends it, or set up how emails are sent",
		Example: "  fibril g mailer welcome\n  fibril g mailer --adapter ses",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			request.name = strings.Join(args, "")
			return generateMailer(command, request, *shared)
		},
	}
	command.Flags().StringVar(&request.adapter, "adapter", "", "set up an adapter: console (prints emails) or ses (AWS)")
	command.Flags().BoolVar(&request.skipTests, "skip-tests", false, skipTestsHelp)
	return command
}

func newDestroyMailerCommand(options *engine.Options) *cobra.Command {
	return &cobra.Command{
		Use:   "mailer <name>",
		Short: "Remove an email, but not how emails are sent",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			found, err := project.Find(".")
			if err != nil {
				return err
			}
			email, err := models.ParseEmail(args[0])
			if err != nil {
				return err
			}
			return destroyFiles(command, found.Root, email.Name(), email.Paths(), *options)
		},
	}
}

func generateMailer(command *cobra.Command, request mailerRequest, options engine.Options) error {
	if request.name == "" && request.adapter == "" {
		return errors.New("name the email, such as fibril g mailer welcome, or pass --adapter ses to send emails with AWS")
	}
	if request.adapter != "" && request.adapter != consoleAdapter && request.adapter != sesAdapter {
		return fmt.Errorf("unknown adapter %q: choose %s or %s", request.adapter, consoleAdapter, sesAdapter)
	}
	found, err := project.Find(".")
	if err != nil {
		return err
	}
	if err := found.CheckMailVersion(request.version); err != nil {
		return err
	}
	plan, err := planMailer(found, request.adapter, request.skipTests)
	if err != nil {
		return err
	}
	var email models.Email
	if request.name != "" {
		if email, err = models.ParseEmail(request.name); err != nil {
			return err
		}
		if err := plan.addEmail(found, email, request.skipTests); err != nil {
			return err
		}
	}
	isAddingSES := request.adapter == sesAdapter && !plan.hasOwnMailer
	report, err := writeGenerated(command, found.Root, plan.files, options)
	if err != nil {
		return err
	}
	printReport(command, report, options.DryRun)
	for _, step := range plan.manual {
		printLine(command, "\n"+step)
	}
	if len(report.Skipped) > 0 {
		printLine(command, "\nThe email already exists. Edit it, or pass --force to replace it.")
	}
	if isAddingSES {
		printSettings(command, found)
	}
	if options.DryRun {
		return nil
	}
	if isAddingSES {
		if err := runnerFor(command, found.Root).Run(command.Context(), "go", "mod", "tidy"); err != nil {
			return fmt.Errorf("the files were written, but the project doesn't have the AWS library yet: run go mod tidy: %w", err)
		}
	}
	if request.name == "" {
		return nil
	}
	if hasTempl(found) && !isFile(found.Root, models.EmailFolder, email.Name()+"_templ.go") {
		return errors.New("the email was written but not compiled: add this line to cmd/server/generate.go, below the other one\n  " + templDirective + "\nthen run make generate")
	}
	printLine(command, fmt.Sprintf("\nEdit it in %s, then send it from a handler:\n  mailers.%s(ctx.Context(), deps.Mailer, address, mailers.%s{...})", models.EmailFolder, email.Function(), email.Type()))
	return nil
}

func planMailer(found project.Project, adapter string, skipTests bool) (mailerPlan, error) {
	if isFolder(found.Root, "handlers", "mailers") || isFolder(found.Root, "routers", "mailers") {
		return mailerPlan{}, errors.New("emails go in " + models.EmailFolder + ", but this project has a resource called mailers: rename it first")
	}
	provided, err := providedMailer(found.Root)
	if err != nil {
		return mailerPlan{}, err
	}
	plan := mailerPlan{hasOwnMailer: provided != "" && provided != generatedMailer}
	declare := func(content []byte) ([]byte, error) { return wiring.Declare(content, mailerDependency) }
	if err := plan.edit(found.Root, "types", declare); err != nil {
		return mailerPlan{}, fmt.Errorf("%w\nGive Deps in types/ this field, then run the command again:\n  Mailer mail.Mailer\nfrom %q. If the name mail is taken, import it as fibrilmail and write Mailer fibrilmail.Mailer", err, mailerDependency.Import)
	}
	if err := plan.connectServer(found, adapter, provided == generatedMailer); err != nil {
		return mailerPlan{}, err
	}
	if !skipTests {
		if err := plan.addTestMailer(found); err != nil {
			return mailerPlan{}, err
		}
	}
	return plan, nil
}

func providedMailer(root string) (string, error) {
	isDeclared, err := declares(root, mailerDependency, nil)
	if err != nil || !isDeclared {
		return "", err
	}
	sources, err := readPackage(root, "cmd/server")
	if err != nil {
		return "", err
	}
	return wiring.Provided(sources, mailerDependency.Name)
}

func (plan *mailerPlan) connectServer(found project.Project, adapter string, isConnected bool) error {
	if plan.hasOwnMailer {
		if adapter != "" {
			plan.manual = append(plan.manual, "This project sets its own Mailer in cmd/server, so nothing changed there. To use this adapter, set it to the mailer that this returns:\n  "+adapterCalls[adapter])
		}
		return nil
	}
	if !isConnected {
		provide := func(content []byte) ([]byte, error) {
			return wiring.Provide(content, mailerDependency.Name, generatedMailer)
		}
		if err := plan.editOrExplain(found.Root, "cmd/server", provide, "In cmd/server, set this in types.Deps{...}:\n  Mailer: newMailer(),"); err != nil {
			return err
		}
	}
	if err := plan.addAdapter(found, adapter); err != nil {
		return err
	}
	return plan.addSettings(found, adapter)
}

func (plan *mailerPlan) addAdapter(found project.Project, adapter string) error {
	known, err := declaredIn(found.Root, "cmd/server")
	if err != nil {
		return err
	}
	if !slices.Contains(known, "newMailer") {
		shared, err := scaffold.EmailSupport{}.Files()
		if err != nil {
			return err
		}
		if isFile(found.Root, adapterPath) {
			return errors.New(adapterPath + " exists but doesn't declare newMailer: rename it first")
		}
		plan.files = append(plan.files, shared...)
	}
	if adapter != sesAdapter {
		return nil
	}
	addCase := func(content []byte) ([]byte, error) {
		return wiring.AddCase(content, "newMailer", sesAdapter, sesCase, "context", "log", "os", sesImport)
	}
	return plan.editOrExplain(found.Root, "cmd/server", addCase, "In newMailer in cmd/server, import "+sesImport+" and add this case:\n  case \"ses\":\n    "+strings.ReplaceAll(sesCase, "\n", "\n    "))
}

func (plan *mailerPlan) addTestMailer(found project.Project) error {
	known, err := declaredIn(found.Root, "types/typestest")
	if err != nil {
		return err
	}
	if slices.Contains(known, "NewDeps") {
		provide := func(content []byte) ([]byte, error) {
			return wiring.Provide(content, mailerDependency.Name, "mailtest.New()", mailtestImport)
		}
		return plan.editOrExplain(found.Root, "types/typestest", provide, "In types/typestest, import "+mailtestImport+" and set this in types.Deps{...}:\n  Mailer: mailtest.New(),")
	}
	missing, err := missingSupport(found, plan.files)
	if err != nil {
		return err
	}
	for _, file := range missing {
		if path.Dir(file.Path) == "types/typestest" {
			plan.files = append(plan.files, file)
		}
	}
	return nil
}

func (plan *mailerPlan) addSettings(found project.Project, adapter string) error {
	settings := []string{"MAILER=" + consoleAdapter}
	if adapter == sesAdapter {
		settings = append(settings, sesSettings...)
	}
	return plan.addLines(found.Root, exampleSettings, settings)
}

func (plan *mailerPlan) addLines(root, name string, settings []string) error {
	current, err := readProjectFile(root, name)
	if err != nil || current == nil {
		return err
	}
	for _, planned := range plan.files {
		if planned.Path == name {
			current = planned.Content
		}
	}
	updated := string(current)
	for _, setting := range settings {
		name, _, _ := strings.Cut(setting, "=")
		if strings.Contains("\n"+updated, "\n"+name+"=") {
			continue
		}
		if updated != "" && !strings.HasSuffix(updated, "\n") {
			updated += "\n"
		}
		updated += setting + "\n"
	}
	if updated != string(current) {
		plan.replace(models.File{Path: name, Content: []byte(updated), Update: true})
	}
	return nil
}

func (plan *mailerPlan) addEmail(found project.Project, email models.Email, skipTests bool) error {
	sources, err := readPackage(found.Root, models.EmailFolder)
	if err != nil {
		return err
	}
	var known []string
	for _, source := range sources {
		if !slices.Contains(email.Paths(), source.Path) {
			known = append(known, resource.DeclaredNames(source.Path, source.Content)...)
		}
	}
	for _, name := range []string{email.Type(), email.Function(), email.View()} {
		if slices.Contains(known, name) {
			return fmt.Errorf("another email already declares %s: choose another name", name)
		}
	}
	files, err := scaffold.Email{Email: email, Module: found.Module, HTML: hasTempl(found)}.Files()
	if err != nil {
		return err
	}
	if skipTests {
		files = scaffold.WithoutTests(files)
	}
	plan.files = append(plan.files, files...)
	return plan.addLayout(found, known)
}

func (plan *mailerPlan) addLayout(found project.Project, known []string) error {
	shared, err := scaffold.EmailSupport{Name: filepath.Base(found.Root), HTML: hasTempl(found)}.Files()
	if err != nil {
		return err
	}
	for _, file := range shared {
		if path.Dir(file.Path) != models.EmailFolder || slices.Contains(known, "layout") {
			continue
		}
		if isFile(found.Root, file.Path) {
			return errors.New(file.Path + " exists but doesn't declare layout: rename it first")
		}
		if file.Content, err = resource.WithoutDeclarations(file.Path, file.Content, known); err != nil {
			return err
		}
		plan.files = append(plan.files, file)
	}
	return nil
}

func (plan *mailerPlan) editOrExplain(root, folder string, change func([]byte) ([]byte, error), explanation string) error {
	err := plan.edit(root, folder, change)
	if errors.Is(err, wiring.ErrUnexpectedShape) || errors.Is(err, wiring.ErrConflict) {
		plan.manual = append(plan.manual, explanation)
		return nil
	}
	return err
}

func (plan *mailerPlan) edit(root, folder string, change func([]byte) ([]byte, error)) error {
	sources, err := readPackage(root, folder)
	if err != nil {
		return err
	}
	for _, planned := range plan.files {
		if path.Dir(planned.Path) != folder {
			continue
		}
		sources = slices.DeleteFunc(sources, func(source models.File) bool { return source.Path == planned.Path })
		sources = append(sources, planned)
	}
	failure := fmt.Errorf("%s: %w", folder, wiring.ErrUnexpectedShape)
	for _, source := range sources {
		changed, err := change(source.Content)
		if errors.Is(err, wiring.ErrUnexpectedShape) {
			failure = fmt.Errorf("%s: %w", source.Path, err)
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", source.Path, err)
		}
		if string(changed) != string(source.Content) {
			plan.replace(models.File{Path: source.Path, Content: changed, Update: true})
		}
		return nil
	}
	return failure
}

func (plan *mailerPlan) replace(file models.File) {
	for index, planned := range plan.files {
		if planned.Path == file.Path {
			plan.files[index].Content = file.Content
			return
		}
	}
	plan.files = append(plan.files, file)
}

func hasTempl(found project.Project) bool {
	return slices.Contains(found.Tools, toolchain.TemplTool)
}

func printSettings(command *cobra.Command, found project.Project) {
	place := "Set these in the environment"
	if found.Config.Database != models.NoDatabase {
		place += " or in .env"
	}
	printLine(command, "\n"+place+" to send emails with SES:\n  MAILER="+sesAdapter+"\n  "+strings.Join(sesSettings, "\n  ")+"\n\nAWS credentials come from the usual places, such as AWS_PROFILE or the role of the machine. MAIL_FROM must be verified in SES.")
}
