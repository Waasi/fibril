package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
)

type authRequest struct {
	provider   string
	version    string
	skipsCheck bool
}

type authPlan struct {
	mailerPlan
	unfilled    []string
	outdated    []string
	isInstalled bool
	isForced    bool
	installed   authParts
	parts       authParts
	provider    string
	change      providerSwitch
	skipsCheck  bool
}

func newGenerateAuthCommand(options *engine.Options) *cobra.Command {
	request := authRequest{version: currentVersion()}
	command := &cobra.Command{
		Use:     "auth",
		Short:   "Generate what signs people in: pages, endpoints for apps, or both",
		Example: "  fibril g auth --provider password\n  fibril g auth --provider clerk",
		Args:    cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			return generateAuth(command, request, *options)
		},
	}
	command.Flags().StringVar(&request.provider, "provider", "", "how people sign in: password or clerk")
	command.Flags().BoolVar(&request.skipsCheck, "skip-check", false, "when switching providers, keep the changes even if the project doesn't compile with them")
	return command
}

func generateAuth(command *cobra.Command, request authRequest, options engine.Options) error {
	if request.provider != passwordProvider && request.provider != clerkProvider {
		return fmt.Errorf("unknown provider %q: pass --provider %s or --provider %s", request.provider, passwordProvider, clerkProvider)
	}
	found, err := project.FindWithDatabase(".")
	if err != nil {
		return err
	}
	checkVersion := found.CheckAuthVersion
	if request.provider == passwordProvider {
		checkVersion = found.CheckPasswordVersion
	}
	if err := checkVersion(request.version); err != nil {
		return err
	}
	plan, err := planAuth(found, request.provider, options.Force)
	if err != nil {
		return err
	}
	if len(plan.outdated) > 0 && !options.Force {
		return errors.New("you changed these files, and " + plan.reason() + ":\n  " + strings.Join(plan.outdated, "\n  ") + "\nCommit them, run the command again with --force, then add your changes back")
	}
	plan.skipsCheck = request.skipsCheck
	report, err := plan.write(command, found.Root, options)
	if err != nil {
		return err
	}
	printReport(command, report, options.DryRun)
	if plan.isSwitch() {
		plan.explainSwitch(command)
	}
	if err := printAppHint(command, found, report); err != nil {
		return err
	}
	for _, step := range plan.manual {
		printLine(command, "\n"+step)
	}
	if len(plan.unfilled) > 0 {
		printLine(command, "\nPeople sign up with "+signUpData[request.provider]+", but the User model also requires "+strings.Join(plan.unfilled, ", ")+". Set a starting value in NewAccount in "+accountFile+", or make it optional.")
	}
	if plan.provider == passwordProvider && plan.isInstalled && !plan.installed.HTML && plan.parts.HTML {
		printLine(command, "\nLinks to reset a password now open the new page at APP_URL. Nothing reads FRONTEND_URL anymore: remove it from .env and .env.example.")
	}
	if plan.provider == clerkProvider && plan.isInstalled && !plan.installed.HTML && plan.parts.HTML {
		printLine(command, "\nAdd the address of the new pages, such as http://localhost:3000, to CLERK_AUTHORIZED_PARTIES in .env, and fill in CLERK_PUBLISHABLE_KEY.")
	}
	open, err := openRoutes(found)
	if err != nil {
		return err
	}
	if len(open) > 0 {
		printLine(command, "\nAnyone can still change data with some routes in these files, or fibril can't tell:\n  "+strings.Join(open, "\n  ")+"\nmake lint reports each one. To ask for a signed-in user, replace conventions.Public with router.middlewares.Authentication.RequireUser there, and typestest.NewDeps() with typestest.NewSignedInDeps() in their handlers' tests. Remove the conventions import where nothing uses it anymore.")
	}
	if options.DryRun {
		return nil
	}
	if compiled := plan.compiled(); compiled != "" && !isFile(found.Root, compiled) {
		return errors.New("the pages were written but not compiled: add this line to cmd/server/generate.go, below the other one\n  " + templDirective + "\nthen run make generate, go mod tidy and fibril db:migrate")
	}
	if err := runnerFor(command, found.Root).Run(command.Context(), "go", "mod", "tidy"); err != nil {
		return fmt.Errorf("the files were written, but the project doesn't have every library yet: run go mod tidy: %w", err)
	}
	if !plan.parts.HTML {
		printLine(command, apiSteps[request.provider])
		return nil
	}
	if request.provider == clerkProvider {
		printLine(command, "\nNext steps:\n  Fill in the CLERK_ settings in .env, from Clerk's dashboard\n  fibril db:migrate\n  fibril server\n\nThen open /sign-up. New routes of fibril g resource and fibril g handler ask for a signed-in user.\nIn Clerk's dashboard, add a webhook for user.created, user.updated and user.deleted that points to /webhooks/clerk, and put its signing secret in CLERK_WEBHOOK_SECRET.\nIn production, set CLERK_AUTHORIZED_PARTIES to the address of the app, such as https://example.com.")
		return nil
	}
	printLine(command, "\nNext steps:\n  fibril db:migrate\n  fibril server\n\nThen open /sign-up. New routes of fibril g resource and fibril g handler ask for a signed-in user.\nIn production, set APP_URL to the address of the app, such as https://example.com.")
	if plan.parts.JSON {
		printLine(command, "Apps get tokens from the same addresses with JSON. In production, set TOKEN_KEY to a key of its own: openssl rand -base64 32")
	}
	return nil
}

func (plan *authPlan) write(command *cobra.Command, root string, options engine.Options) (models.Report, error) {
	if plan.isSwitch() {
		options.Force = false
		return plan.switchProvider(command, root, options)
	}
	if err := plan.listPublicWrites(root, plan.isForced); err != nil {
		return models.Report{}, err
	}
	if plan.addsParts() {
		plan.replaceOutdated()
		options.Force = false
	}
	return writeGenerated(command, root, plan.files, options)
}

func planAuth(found project.Project, provider string, isForced bool) (authPlan, error) {
	isInstalled, err := hasAuthentication(found.Root)
	if err != nil {
		return authPlan{}, err
	}
	plan := authPlan{provider: provider, isInstalled: isInstalled}
	if isInstalled {
		if plan.change.from, err = replacedProvider(found.Root, provider); err != nil {
			return authPlan{}, err
		}
	}
	if err := plan.chooseParts(found); err != nil {
		return authPlan{}, err
	}
	if plan.parts.HTML && !isFolder(found.Root, "middlewares", "crossorigin") {
		return authPlan{}, errors.New("sign-in needs middlewares/crossorigin, which refuses forms sent from other sites, but this project doesn't have it: copy it from a new project")
	}
	if plan.isSwitch() {
		if err := plan.prepareSwitch(found); err != nil {
			return authPlan{}, err
		}
	}
	if !isInstalled {
		if err := plan.checkNames(found); err != nil {
			return authPlan{}, err
		}
	}
	if err := plan.addProvider(found); err != nil {
		return authPlan{}, err
	}
	var components []models.File
	if plan.parts.HTML {
		if components, err = missingComponents(found); err != nil {
			return authPlan{}, err
		}
	}
	if plan.files, err = withSupport(found, append(plan.files, components...), false); err != nil {
		return authPlan{}, err
	}
	if provider == clerkProvider && plan.parts.HTML {
		if err := plan.connectClerkPages(found.Root); err != nil {
			return authPlan{}, err
		}
	}
	plan.isForced = isForced && !plan.addsParts() && !plan.isSwitch()
	if err := plan.connect(found); err != nil || !plan.isSwitch() {
		return plan, err
	}
	return plan, plan.finishSwitch(found)
}

func (plan *authPlan) listPublicWrites(root string, isForced bool) error {
	index := slices.IndexFunc(plan.files, func(file models.File) bool { return file.Path == signInRoutesFile })
	current, err := readProjectFile(root, signInRoutesFile)
	if err != nil || index < 0 {
		return err
	}
	isReplaced := isForced || plan.files[index].Update || slices.Contains(plan.outdated, signInRoutesFile)
	if current != nil && (!isReplaced || bytes.Equal(current, plan.files[index].Content)) {
		return nil
	}
	config, err := readProjectFile(root, project.ConfigFilename)
	if err != nil {
		return err
	}
	updated, err := project.AddPublicWrites(config, scaffold.PublicWrites(plan.files[index].Content))
	if err != nil || bytes.Equal(updated, config) {
		return err
	}
	plan.files = append(plan.files, models.File{Path: project.ConfigFilename, Content: updated, Update: true})
	return nil
}

func openRoutes(found project.Project) ([]string, error) {
	var open []string
	err := filepath.WalkDir(filepath.Join(found.Root, "routers"), func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return err
		}
		relative, err := filepath.Rel(found.Root, name)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == signInRoutesFile {
			return nil
		}
		content, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if isOpen, err := resource.HasOpenWrites(content, found.Config.PublicWrites); isOpen || err != nil {
			open = append(open, relative)
		}
		return nil
	})
	return open, err
}

func (plan *authPlan) addProvider(found project.Project) error {
	if plan.provider == clerkProvider {
		if err := plan.addUser(found); err != nil {
			return err
		}
		return plan.addAuthentication(found)
	}
	known, err := declaredIn(found.Root, models.EmailFolder)
	if err != nil {
		return err
	}
	if plan.mailerPlan, err = planMailer(found, "", false); err != nil {
		return err
	}
	if err := plan.addUser(found); err != nil {
		return err
	}
	if err := plan.addAuthentication(found); err != nil {
		return err
	}
	return plan.addLayout(found, known)
}

func hasAuthentication(root string) (bool, error) {
	hasField, err := declares(root, authDependency, nil)
	if err != nil || !hasField {
		return false, err
	}
	known, err := declaredIn(root, "types")
	return slices.Contains(known, authDependency.Type), err
}

func signsIn(root string, skipTests bool) (bool, error) {
	if !isFolder(root, "middlewares", "authentication") {
		return false, nil
	}
	isInstalled, err := hasAuthentication(root)
	if err != nil || !isInstalled || skipTests {
		return isInstalled, err
	}
	helpers, err := declaredIn(root, "types/typestest")
	if err != nil || slices.Contains(helpers, "NewSignedInDeps") {
		return true, err
	}
	provider, err := installedProvider(root)
	if err != nil {
		return true, err
	}
	return true, fmt.Errorf("new tests sign in with NewSignedInDeps, which types/typestest doesn't have: move types/typestest/authentication.go away if it exists, run fibril g auth --provider %s to write it again, then add your changes back. Or pass --skip-tests", provider)
}

func installedProvider(root string) (string, error) {
	content, err := readProjectFile(root, signInTypesFile)
	if err != nil {
		return "", err
	}
	fields, err := wiring.Fields(content, "Authentication")
	if err != nil {
		return "", fmt.Errorf("%s: %w", signInTypesFile, err)
	}
	for provider, name := range providerFields {
		if slices.ContainsFunc(fields, func(field wiring.Field) bool { return field.Name == name }) {
			return provider, nil
		}
	}
	return "password|clerk", nil
}

func replacedProvider(root, provider string) (string, error) {
	content, err := readProjectFile(root, signInTypesFile)
	if err != nil {
		return "", err
	}
	if content == nil {
		return "", errors.New("the " + authDependency.Type + " type isn't in " + signInTypesFile + ": move it back to that file first")
	}
	fields, err := wiring.Fields(content, "Authentication")
	if err != nil {
		return "", fmt.Errorf("%s: %w", signInTypesFile, err)
	}
	for other, name := range providerFields {
		if other != provider && slices.ContainsFunc(fields, func(field wiring.Field) bool { return field.Name == name }) {
			return other, nil
		}
	}
	return "", nil
}

func (plan *authPlan) addAuthentication(found project.Project) error {
	if plan.isSwitch() {
		return plan.replaceProvider(found.Root)
	}
	files, err := plan.parts.files(found.Module, plan.provider)
	if err != nil {
		return err
	}
	if plan.isInstalled {
		current, err := plan.installed.installedFiles(found.Root, found.Module, plan.provider)
		if err != nil {
			return err
		}
		edited, err := replaceInstalled(found.Root, files, current)
		if err != nil {
			return err
		}
		if plan.addsParts() {
			plan.outdated = edited
		}
	}
	plan.files = append(plan.files, files...)
	return nil
}

func (plan *authPlan) replaceOutdated() {
	for index, file := range plan.files {
		if slices.Contains(plan.outdated, file.Path) {
			plan.files[index].Update = true
		}
	}
}

func replaceInstalled(root string, files, installed []models.File) ([]string, error) {
	var edited []string
	for index, file := range files {
		var known []byte
		if position := slices.IndexFunc(installed, func(other models.File) bool { return other.Path == file.Path }); position >= 0 {
			known = installed[position].Content
		}
		current, err := readProjectFile(root, file.Path)
		if err != nil {
			return nil, err
		}
		switch {
		case current == nil || bytes.Equal(known, file.Content) || bytes.Equal(current, file.Content):
		case known != nil && bytes.Equal(current, known):
			files[index].Update = true
		default:
			edited = append(edited, file.Path)
		}
	}
	return edited, nil
}

func (plan *authPlan) addUser(found project.Project) error {
	if plan.isSwitch() {
		return plan.switchUser(found)
	}
	sources, err := readPackage(found.Root, "pkgs/models/users")
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		model, err := schema.NewUserModel(plan.provider == clerkProvider)
		if err != nil {
			return err
		}
		files, err := scaffold.Model{Model: model, Module: found.Module}.Files()
		plan.files = append(plan.files, files...)
		return err
	}
	fields, err := userFields(sources)
	if err != nil {
		return err
	}
	if err := userChecks[plan.provider](fields); err != nil {
		return err
	}
	stores, err := declaredIn(found.Root, "pkgs/mongo")
	if err != nil {
		return err
	}
	if !slices.Contains(stores, "NewUserStore") {
		return errors.New("the User model has no store: pkgs/mongo doesn't declare NewUserStore")
	}
	if isFile(found.Root, accountFile) {
		return nil
	}
	for _, field := range fields {
		if !slices.Contains(filledFields[plan.provider], field.Name) && isRequired(field) {
			plan.unfilled = append(plan.unfilled, field.Name)
		}
	}
	return nil
}

func checkPasswordUser(fields []wiring.Field) error {
	if slices.ContainsFunc(fields, func(field wiring.Field) bool { return isStoredAs(field, "Email", "email") }) {
		return nil
	}
	return errors.New("people sign in with an email, but the User model has none. Give it this field in pkgs/models/users, then run the command again:\n  Email string `json:\"email\" bson:\"email\" validate:\"required,email\"`")
}

func isStoredAs(field wiring.Field, name, key string) bool {
	stored, _, _ := strings.Cut(field.Tag.Get("bson"), ",")
	return field.Name == name && field.Type == "string" && stored == key
}

func isRequired(field wiring.Field) bool {
	return slices.Contains(strings.Split(field.Tag.Get("validate"), ","), "required")
}

func userFields(sources []models.File) ([]wiring.Field, error) {
	for _, source := range sources {
		fields, err := wiring.Fields(source.Content, "User")
		if errors.Is(err, wiring.ErrUnexpectedShape) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", source.Path, err)
		}
		return fields, nil
	}
	return nil, errors.New("pkgs/models/users doesn't declare a User struct")
}

func (plan *authPlan) connect(found project.Project) error {
	declare := func(content []byte) ([]byte, error) { return wiring.Declare(content, authDependency) }
	if err := plan.edit(found.Root, "types", declare); err != nil {
		return fmt.Errorf("%w\nGive Deps in types/ this field, then run the command again:\n  Auth Authentication", err)
	}
	if err := plan.connectAuthentication(found.Root); err != nil {
		return err
	}
	for _, step := range []struct {
		folder, explanation string
		change              func(content []byte) ([]byte, error)
	}{
		{"cmd/migrate", "In cmd/migrate, add this after runner.AfterUp(...), so that fibril db:migrate creates the indexes that sign-in needs:\n  .AfterUp(" + authenticationIndex + ")", func(content []byte) ([]byte, error) {
			return wiring.Chain(content, "AfterUp", authenticationIndex)
		}},
		{"routers", "In routers/app.go, add this as the last argument of app.Use(...), so that the app knows who is signed in:\n  shared.Authentication.Authenticate", func(content []byte) ([]byte, error) {
			return wiring.Use(content, "Authentication.Authenticate")
		}},
		{"types/typestest", "In types/typestest, pass what NewDeps returns through this function, so that tests can sign in:\n  withAuthentication(types.Deps{...})", func(content []byte) ([]byte, error) {
			return wiring.Wrap(content, "withAuthentication")
		}},
	} {
		if err := plan.editOrExplain(found.Root, step.folder, step.change, step.explanation); err != nil {
			return err
		}
	}
	return plan.addSettings(found.Root)
}

func newTokenKey() string {
	key := make([]byte, tokenKeyLength)
	_, _ = rand.Read(key)
	return base64.StdEncoding.EncodeToString(key)
}

func (plan *authPlan) connectAuthentication(root string) error {
	const explanation = "In cmd/server, set this in types.Deps{...}, with the database that mongo.Open() returned:\n  Auth: newAuthentication(database),"
	sources, err := readPackage(root, "cmd/server")
	if err != nil {
		return err
	}
	current, err := wiring.Provided(sources, authDependency.Name)
	if err != nil || current != "" {
		return err
	}
	stores, err := wiring.Provided(sources, "Models")
	if err != nil {
		return err
	}
	database := serverModels.FindStringSubmatch(stores)
	if database == nil {
		plan.manual = append(plan.manual, explanation)
		return nil
	}
	provide := func(content []byte) ([]byte, error) {
		return wiring.Provide(content, authDependency.Name, "newAuthentication("+database[1]+")")
	}
	return plan.editOrExplain(root, "cmd/server", provide, explanation)
}
