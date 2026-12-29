package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/toolchain"
)

const neverReleased = "v0.999.0"

const typesWithMailer = "package types\n\nimport \"github.com/waasi/fibril/pkgs/mail\"\n\ntype Deps struct {\n\tMailer mail.Mailer\n}\n"

func seedWholeProject(t *testing.T, formats []models.Format, database models.Database) string {
	t.Helper()
	root := t.TempDir()
	files, err := scaffold.Project{Name: "demo", Module: "demo", Formats: formats, Database: database, FibrilVersion: neverReleased}.Files()
	if err != nil {
		t.Fatal(err)
	}
	config, err := project.ConfigFile(models.Config{Formats: formats, Database: database})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range append(files, config) {
		if file.Path != "cmd/server/generate.go" {
			writeSeed(t, root, file.Path, string(file.Content))
		}
	}
	t.Chdir(root)
	return root
}

func readSeed(t *testing.T, root, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func generatePlan(t *testing.T, root, adapter string) mailerPlan {
	t.Helper()
	found, err := project.Find(root)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planMailer(found, adapter, false)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func applyPlan(t *testing.T, root string, plan mailerPlan) {
	t.Helper()
	for _, file := range plan.files {
		writeSeed(t, root, file.Path, string(file.Content))
	}
}

func TestAnEmailIsWrittenAndConnected(t *testing.T) {
	for name, test := range map[string]struct {
		formats  []models.Format
		database models.Database
		hasHTML  bool
	}{
		"pages":               {[]models.Format{models.HTML, models.JSON}, models.Mongo, true},
		"JSON only":           {[]models.Format{models.JSON}, models.Mongo, false},
		"without a database":  {[]models.Format{models.JSON}, models.NoDatabase, false},
		"pages, no database":  {[]models.Format{models.HTML}, models.NoDatabase, true},
		"XML with a database": {[]models.Format{models.XML}, models.Mongo, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := seedWholeProject(t, test.formats, test.database)
			output, err := execute(t, "", "g", "mailer", "password_reset")
			if isUncompiled := err != nil && strings.Contains(err.Error(), "not compiled"); isUncompiled != test.hasHTML || (err != nil && !isUncompiled) {
				t.Fatalf("%v\n%s", err, output)
			}
			for file, want := range map[string]string{
				"types/types.go":                       "Mailer mail.Mailer",
				"types/typestest/deps.go":              "mailtest.New()",
				"cmd/server/main.go":                   "Mailer: newMailer()",
				"cmd/server/mailer.go":                 "func newMailer()",
				"views/mailers/password_reset.go":      "func SendPasswordReset(",
				"views/mailers/password_reset_test.go": "TestSendPasswordReset",
			} {
				if content := readSeed(t, root, file); strings.Count(content, want) != 1 {
					t.Errorf("%s should have %q once:\n%s", file, want, content)
				}
			}
			for _, file := range []string{"views/mailers/password_reset.templ", "views/mailers/layout.templ"} {
				if isFile(root, file) != test.hasHTML {
					t.Errorf("%s exists: %v", file, !test.hasHTML)
				}
			}
			if hasExample := isFile(root, ".env.example"); hasExample != (test.database == models.Mongo) || hasExample && !strings.HasSuffix(readSeed(t, root, ".env.example"), "\nMAILER=console\n") {
				t.Error("the settings are wrong")
			}
			before := readSeed(t, root, "cmd/server/main.go") + readSeed(t, root, "types/types.go") + readSeed(t, root, "types/typestest/deps.go")
			if output, err := execute(t, "", "g", "mailer", "welcome"); err != nil && !test.hasHTML {
				t.Fatalf("%v\n%s", err, output)
			}
			if after := readSeed(t, root, "cmd/server/main.go") + readSeed(t, root, "types/types.go") + readSeed(t, root, "types/typestest/deps.go"); after != before {
				t.Errorf("a second email changed the wiring:\n%s", after)
			}
		})
	}
}

func TestSESIsAddedOnceAndSurvivesForce(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	if output, err := execute(t, "", "g", "mailer", "welcome"); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	writeSeed(t, root, "cmd/server/mailer.go", strings.Replace(readSeed(t, root, "cmd/server/mailer.go"), "emails are printed here", "emails stay here", 1))
	applyPlan(t, root, generatePlan(t, root, sesAdapter))
	wired := readSeed(t, root, "cmd/server/mailer.go")
	for _, want := range []string{`case "ses":`, `os.Getenv("MAIL_FROM")`, `"` + sesImport + `"`, `"context"`, "emails stay here"} {
		if strings.Count(wired, want) != 1 {
			t.Errorf("%q should be there once:\n%s", want, wired)
		}
	}
	settings := readSeed(t, root, ".env.example")
	if !strings.HasSuffix(settings, "MAILER=console\nMAIL_FROM=shop@example.com\nAWS_REGION=us-east-1\n") {
		t.Errorf("settings:\n%s", settings)
	}
	if again := generatePlan(t, root, sesAdapter); len(again.files) != 0 || len(again.manual) != 0 {
		t.Errorf("a second time changes %+v", again)
	}
	writeSeed(t, root, "views/mailers/welcome.go", "package mailers\n")
	if output, err := execute(t, "", "g", "mailer", "welcome", "--force"); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	if readSeed(t, root, "cmd/server/mailer.go") != wired || !strings.Contains(readSeed(t, root, "views/mailers/welcome.go"), "SendWelcome") {
		t.Error("--force changed the adapters or kept the email")
	}
}

func TestSESCanBeTheFirstCommand(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.NoDatabase)
	plan := generatePlan(t, root, sesAdapter)
	applyPlan(t, root, plan)
	if content := readSeed(t, root, "cmd/server/mailer.go"); !strings.Contains(content, `case "ses":`) || !strings.Contains(content, `case "console":`) || len(plan.manual) != 0 {
		t.Errorf("%v\n%s", plan.manual, content)
	}
	if isFolder(root, "views", "mailers") || isFile(root, ".env.example") {
		t.Error("the adapter alone wrote an email or settings that nothing reads")
	}
	output, err := execute(t, "", "g", "mailer", "--adapter", "ses", "--dry-run")
	if err != nil || !strings.Contains(output, "MAIL_FROM=") || strings.Contains(output, ".env") {
		t.Errorf("%v\n%s", err, output)
	}
}

func TestExistingEmailsAndLayoutsAreKept(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.HTML}, models.NoDatabase)
	if _, err := execute(t, "", "g", "mailer", "welcome"); err == nil || !strings.Contains(err.Error(), "not compiled") {
		t.Fatal(err)
	}
	writeSeed(t, root, "views/mailers/layout.templ", "package mailers\n\ntempl layout(title string) {\n\t<p>mine</p>\n}\n")
	writeSeed(t, root, "views/mailers/buttons.templ", "package mailers\n\ntempl button(label, link string) {\n}\n")
	writeSeed(t, root, "views/mailers/welcome.go", "package mailers\n\ntype Welcome struct{ Mine string }\n")
	output, err := execute(t, "", "g", "mailer", "welcome")
	if err == nil || !strings.Contains(output, "already exists") || !strings.Contains(readSeed(t, root, "views/mailers/welcome.go"), "Mine") {
		t.Errorf("%v\n%s", err, output)
	}
	if _, err := execute(t, "", "g", "mailer", "welcome", "--force"); err == nil || !strings.Contains(readSeed(t, root, "views/mailers/welcome.go"), "SendWelcome") {
		t.Errorf("--force kept the email: %v", err)
	}
	if !strings.Contains(readSeed(t, root, "views/mailers/layout.templ"), "mine") {
		t.Error("the layout was replaced")
	}
	if err := os.Remove(filepath.Join(root, "views/mailers/layout.templ")); err != nil {
		t.Fatal(err)
	}
	_, _ = execute(t, "", "g", "mailer", "goodbye")
	if layout := readSeed(t, root, "views/mailers/layout.templ"); !strings.Contains(layout, "templ layout(") || strings.Contains(layout, "templ button(") {
		t.Errorf("a view is declared twice or missing:\n%s", layout)
	}
}

func TestMailersExplainWhatTheyCannotDo(t *testing.T) {
	const ownMailer = "package types\n\ntype Mailer interface{ Deliver() }\n\ntype Deps struct {\n\tMailer Mailer\n}\n"
	for name, test := range map[string]struct {
		files map[string]string
		args  []string
		want  string
	}{
		"nothing to do":       {nil, nil, "name the email"},
		"unknown adapter":     {nil, []string{"--adapter", "smtp"}, "choose console or ses"},
		"bad name":            {nil, []string{"welcome_test"}, "only builds for"},
		"own mailer":          {map[string]string{"types/types.go": ownMailer}, []string{"welcome"}, "\n  Mailer mail.Mailer"},
		"no dependencies":     {map[string]string{"types/types.go": "package types\n"}, []string{"welcome"}, "no struct Deps"},
		"a mailers resource":  {map[string]string{"handlers/mailers/types.go": "package mailers\n"}, []string{"welcome"}, "a resource called mailers"},
		"other file in place": {map[string]string{"cmd/server/mailer.go": "package main\n"}, []string{"welcome"}, "doesn't declare newMailer"},
		"taken type":          {map[string]string{"views/mailers/other.go": "package mailers\n\ntype Welcome struct{}\n"}, []string{"welcome"}, "already declares Welcome"},
		"taken function":      {map[string]string{"views/mailers/other.go": "package mailers\n\nfunc SendWelcome() {}\n"}, []string{"welcome"}, "already declares SendWelcome"},
		"a taken import":      {map[string]string{"types/types.go": "package types\n\nimport \"net/mail\"\n\ntype Deps struct {\n\tFrom mail.Address\n}\n"}, []string{"welcome"}, "Mailer fibrilmail.Mailer"},
	} {
		t.Run(name, func(t *testing.T) {
			root := seedWholeProject(t, []models.Format{models.JSON}, models.NoDatabase)
			for file, content := range test.files {
				writeSeed(t, root, file, content)
			}
			before := readSeed(t, root, "cmd/server/main.go") + readSeed(t, root, "types/types.go")
			if output, err := execute(t, "", append([]string{"g", "mailer"}, test.args...)...); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v\n%s", err, output)
			}
			if after := readSeed(t, root, "cmd/server/main.go") + readSeed(t, root, "types/types.go"); after != before || isFile(root, "views/mailers/welcome.go") {
				t.Error("something was written")
			}
		})
	}
}

func TestUnusualWiringIsExplained(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.NoDatabase)
	writeSeed(t, root, "cmd/server/main.go", "package main\n\nfunc main() { serve(buildDeps()) }\n")
	writeSeed(t, root, "cmd/server/email.go", "package main\n\nfunc newMailer() mail.Mailer { return nil }\n")
	writeSeed(t, root, "types/typestest/deps.go", "package typestest\n\nfunc NewDeps() types.Deps { var deps types.Deps; return deps }\n")
	plan := generatePlan(t, root, sesAdapter)
	explained := strings.Join(plan.manual, "\n")
	for _, want := range []string{"Mailer: newMailer(),", `case "ses":`, sesImport, "Mailer: mailtest.New(),", mailtestImport} {
		if !strings.Contains(explained, want) {
			t.Errorf("%q is not explained:\n%s", want, explained)
		}
	}
	if len(plan.files) != 1 || plan.files[0].Path != "types/types.go" {
		t.Errorf("wrote %+v", plan.files)
	}
}

func TestTestDependenciesCreatedLaterHaveAMailer(t *testing.T) {
	for _, isFirst := range []bool{true, false} {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.NoDatabase)
		if err := os.RemoveAll(filepath.Join(root, "types/typestest")); err != nil {
			t.Fatal(err)
		}
		command := []string{"g", "mailer", "welcome"}
		if !isFirst {
			if output, err := execute(t, "", append(command, "--skip-tests")...); err != nil || isFolder(root, "types", "typestest") || isFile(root, "views/mailers/welcome_test.go") {
				t.Fatalf("--skip-tests wrote tests: %v\n%s", err, output)
			}
			command = []string{"g", "handler", "order", "index"}
		}
		if output, err := execute(t, "", command...); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		if deps := readSeed(t, root, "types/typestest/deps.go"); !strings.Contains(deps, "Mailer: mailtest.New()") {
			t.Errorf("%v:\n%s", command, deps)
		}
	}
}

func TestAnEmailCanBeRemoved(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.NoDatabase)
	for _, name := range []string{"welcome", "goodbye"} {
		if output, err := execute(t, "", "g", "mailer", name); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
	}
	output, err := execute(t, "", "d", "mailer", "welcome", "--force")
	if err != nil || strings.Contains(output, "edited") {
		t.Fatalf("%v\n%s", err, output)
	}
	if isFile(root, "views/mailers/welcome.go") || isFile(root, "views/mailers/welcome_test.go") || !isFile(root, "views/mailers/goodbye.go") || !isFile(root, "cmd/server/mailer.go") {
		t.Error("removed the wrong files")
	}
	if _, err := execute(t, "", "d", "mailer", "welcome", "--force"); err == nil {
		t.Error("removing it again succeeded")
	}
}

func TestSeededProjectsHaveTemplOnlyWithPages(t *testing.T) {
	for _, formats := range [][]models.Format{{models.HTML}, {models.JSON}} {
		found, err := project.Find(seedWholeProject(t, formats, models.NoDatabase))
		if err != nil || slices.Contains(found.Tools, toolchain.TemplTool) != (formats[0] == models.HTML) {
			t.Errorf("%v: %v, %v", formats, found.Tools, err)
		}
	}
}

func TestProjectsWithoutTheMailPackageAreRefused(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	writeSeed(t, root, "go.mod", "module demo\n\ngo 1.27.5\n\nrequire github.com/waasi/fibril v0.4.0\n")
	before := readSeed(t, root, "types/types.go") + readSeed(t, root, ".env.example")
	err := generateMailer(newRootCommand(), mailerRequest{name: "welcome", version: "v0.5.0"}, engine.Options{})
	if !errors.Is(err, project.ErrOldFibril) {
		t.Errorf("got %v", err)
	}
	if readSeed(t, root, "types/types.go")+readSeed(t, root, ".env.example") != before || isFolder(root, "views", "mailers") || isFile(root, "cmd/server/mailer.go") {
		t.Error("something was written")
	}
}

func TestOnlyRoutesNeedAFibrilThatDeclaresAccess(t *testing.T) {
	for name, generate := range map[string]func(command *cobra.Command) error{
		"handlers/report": func(command *cobra.Command) error {
			return generateHandler(command, "report", []string{"index"}, handlerOptions{Options: &engine.Options{}, version: "v0.5.0"})
		},
		"handlers/invoice": func(command *cobra.Command) error {
			return generateResource(command, "invoice", []string{"title:string!"}, resourceOptions{Options: &engine.Options{}, version: "v0.5.0"})
		},
		"pkgs/models/invoices": func(command *cobra.Command) error {
			return generateModel(command, "invoice", []string{"title:string!"}, modelOptions{Options: &engine.Options{}, version: "v0.5.0"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
			writeSeed(t, root, "go.mod", "module demo\n\ngo 1.27.5\n\nrequire github.com/waasi/fibril v0.4.0\n")
			hasRoutes := strings.HasPrefix(name, "handlers/")
			command := newRootCommand()
			command.SetContext(t.Context())
			if err := generate(command); errors.Is(err, project.ErrOldFibril) != hasRoutes || (err != nil) != hasRoutes {
				t.Errorf("got %v", err)
			}
			if isFolder(root, "pkgs", "models", "invoices") == hasRoutes || isFolder(root, "handlers", "report") || isFolder(root, "handlers", "invoice") {
				t.Error("the wrong files were written")
			}
		})
	}
}

func TestAMailerOfYourOwnIsKept(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"in the literal": {"cmd/server/main.go": "package main\n\nfunc main() { serve(types.Deps{Mailer: smtp.New()}) }\n"},
		"renamed": {
			"cmd/server/main.go":   "package main\n\nfunc main() { serve(types.Deps{Mailer: buildMailer()}) }\n",
			"cmd/server/mailer.go": "package main\n\nfunc buildMailer() mail.Mailer { return nil }\n",
		},
		"assigned":                {"cmd/server/main.go": "package main\n\nfunc main() { var deps types.Deps; deps.Mailer = smtp.New(); serve(deps) }\n"},
		"assigned after the rest": {"cmd/server/main.go": "package main\n\nfunc main() { deps := types.Deps{Pinger: ping}; deps.Mailer = smtp.New(); serve(deps) }\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
			writeSeed(t, root, "types/types.go", typesWithMailer)
			for file, content := range files {
				writeSeed(t, root, file, content)
			}
			settings, server := readSeed(t, root, ".env.example"), readSeed(t, root, "cmd/server/main.go")
			for _, args := range [][]string{{"invoice"}, {"receipt", "--adapter", "ses"}, {"--adapter", "console"}} {
				output, err := execute(t, "", append([]string{"g", "mailer"}, args...)...)
				if err != nil {
					t.Fatalf("%v: %v\n%s", args, err, output)
				}
				if isExplained := strings.Contains(output, "sets its own Mailer"); isExplained != (len(args) > 1) || strings.Contains(output, "MAILER=") {
					t.Errorf("%v explained %v:\n%s", args, isExplained, output)
				}
			}
			if isFile(root, "cmd/server/mailer.go") != (name == "renamed") || strings.Contains(readSeed(t, root, "cmd/server/main.go"), "newMailer") {
				t.Error("an unused adapter was added")
			}
			if readSeed(t, root, ".env.example") != settings || readSeed(t, root, "cmd/server/main.go") != server || !isFile(root, "views/mailers/invoice.go") {
				t.Error("the server or its settings changed, or the email is missing")
			}
		})
	}
}

func TestAMissingMailerIsReportedUntilItIsSet(t *testing.T) {
	const elsewhere = "package main\n\nfunc main() { server.Mailer = nil; serve(buildDeps()) }\n"
	for name, types := range map[string]string{"declared by hand": typesWithMailer, "not declared": "package types\n\ntype Deps struct{}\n"} {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.NoDatabase)
		writeSeed(t, root, "types/types.go", types)
		writeSeed(t, root, "cmd/server/main.go", "package main\n\nfunc main() { serve(buildDeps()) }\n")
		if name == "not declared" {
			writeSeed(t, root, "cmd/server/main.go", elsewhere)
		}
		output, err := execute(t, "", "g", "mailer", "welcome")
		if err != nil || !strings.Contains(output, "Mailer: newMailer(),") || !isFile(root, "cmd/server/mailer.go") {
			t.Errorf("%s: nothing says that the server has no mailer: %v\n%s", name, err, output)
		}
		writeSeed(t, root, "cmd/server/main.go", "package main\n\nfunc main() { var deps types.Deps; deps.Mailer = newMailer(); serve(deps) }\n")
		output, err = execute(t, "", "g", "mailer", "goodbye")
		if err != nil || strings.Contains(output, "Mailer: newMailer(),") {
			t.Errorf("%s: a mailer that is set is still reported: %v\n%s", name, err, output)
		}
		if plan := generatePlan(t, root, sesAdapter); plan.hasOwnMailer || len(plan.manual) != 0 {
			t.Errorf("%s: SES can't be added: %v", name, plan.manual)
		}
	}
}

func TestAnotherMailerFieldDoesNotHideTheServersMailer(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	if output, err := execute(t, "", "g", "mailer", "welcome"); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	writeSeed(t, root, "cmd/server/jobs.go", "package main\n\nfunc start(deps types.Deps) { worker.Mailer = deps.Mailer }\n")
	plan := generatePlan(t, root, sesAdapter)
	applyPlan(t, root, plan)
	if plan.hasOwnMailer || len(plan.manual) != 0 || !strings.Contains(readSeed(t, root, "cmd/server/mailer.go"), `case "ses":`) {
		t.Errorf("SES was not added: %v", plan.manual)
	}
}

func TestSyntaxErrorsNameTheirFile(t *testing.T) {
	for _, file := range []string{"types/types.go", "cmd/server/main.go", "types/typestest/deps.go"} {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.NoDatabase)
		if output, err := execute(t, "", "g", "mailer", "welcome"); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		writeSeed(t, root, file, readSeed(t, root, file)+"\nfunc unfinished( {\n")
		for _, args := range [][]string{{"g", "mailer", "goodbye"}, {"g", "mailer", "--adapter", "ses", "--dry-run"}} {
			if output, err := execute(t, "", args...); err == nil || !strings.Contains(err.Error(), file) {
				t.Errorf("%s, %v: got %v\n%s", file, args, err, output)
			}
		}
	}
}

func TestEmailsShowTheNameOfTheProjectFolder(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.HTML}, models.NoDatabase)
	if _, err := execute(t, "", "g", "mailer", "welcome"); err == nil {
		t.Fatal("nothing says that the email was not compiled")
	}
	if layout := readSeed(t, root, "views/mailers/layout.templ"); !strings.Contains(layout, ">"+filepath.Base(root)+"<") {
		t.Errorf("got %s", layout)
	}
}
