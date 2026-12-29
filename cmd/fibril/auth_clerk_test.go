package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/models"
)

const clerkUser = `package users

import "github.com/waasi/fibril/pkgs/data"

type User struct {
	data.Record ` + "`bson:\",inline\"`" + `
	Email       string ` + "`json:\"email\" bson:\"email\" validate:\"omitempty,email\"`" + `
	ClerkID     string ` + "`json:\"clerkId\" bson:\"clerkId\" validate:\"required\"`" + `
	Name        string ` + "`json:\"name\" bson:\"name\" validate:\"required\"`" + `
}
`

func installClerk(t *testing.T) string {
	t.Helper()
	output, err := execute(t, "", "g", "auth", "--provider", "clerk")
	if err == nil || !strings.Contains(err.Error(), "not compiled") {
		t.Fatalf("%v\n%s", err, output)
	}
	return output
}

func TestClerkIsWrittenAndConnectedOnce(t *testing.T) {
	for _, formats := range [][]models.Format{pages(), {models.HTML}} {
		root := seedWholeProject(t, formats, models.Mongo)
		writeSeed(t, root, ".env", "MONGO_DB=demo\n")
		installClerk(t)
		for file, wanted := range map[string][]string{
			"types/types.go":                   {"Auth Authentication"},
			"cmd/server/main.go":               {"Auth: newAuthentication(database)"},
			"cmd/migrate/main.go":              {".AfterUp(createAuthenticationIndexes)"},
			"routers/app.go":                   {"shared.Authentication.Authenticate)"},
			"types/typestest/deps.go":          {"withAuthentication(types.Deps{"},
			".env.example":                     {"CLERK_ISSUER=\n", "CLERK_SECRET_KEY=\n", "CLERK_PUBLISHABLE_KEY=\n", "CLERK_WEBHOOK_SECRET=\n", "CLERK_AUTHORIZED_PARTIES=http://localhost:3000\n", "CLERK_ACCEPT_MISSING_PARTY=false\n"},
			".env":                             {"CLERK_SECRET_KEY=\n"},
			"pkgs/models/users/types.go":       {"ClerkID "},
			"pkgs/models/users/account.go":     {"func NewAccount("},
			"views/components/page.templ":      {"\t\t\t@clerk()\n\t\t</head>"},
			"views/components/clerk.templ":     {"templ clerk()"},
			"routers/authentication/routes.go": {`app.Post("/webhooks/clerk"`},
		} {
			content := readSeed(t, root, file)
			for _, want := range wanted {
				if strings.Count(content, want) != 1 {
					t.Errorf("%s should have %q once:\n%s", file, want, content)
				}
			}
		}
		for _, setting := range []string{"TOKEN_KEY", "MAILER", "APP_URL"} {
			if strings.Contains(readSeed(t, root, ".env.example"), setting) {
				t.Errorf("Clerk doesn't need %s", setting)
			}
		}
		before := snapshotOf(t, root)
		installClerk(t)
		checkUnchanged(t, before, snapshotOf(t, root))
	}
}

func TestAProjectHasOneProvider(t *testing.T) {
	for installed, other := range map[string]string{"password": "clerk", "clerk": "password"} {
		root := seedWholeProject(t, pages(), models.Mongo)
		if output, err := execute(t, "", "g", "auth", "--provider", installed); err == nil || !strings.Contains(err.Error(), "not compiled") {
			t.Fatalf("%v\n%s", err, output)
		}
		before := snapshotOf(t, root)
		if output, err := execute(t, "", "g", "auth", "--provider", other); err == nil || !strings.Contains(err.Error(), "already signs people in with "+installed) {
			t.Errorf("%s after %s: %v\n%s", other, installed, err, output)
		}
		checkUnchanged(t, before, snapshotOf(t, root))
	}
}

func TestClerkUsesYourUserModel(t *testing.T) {
	root := seedWholeProject(t, pages(), models.Mongo)
	writeSeed(t, root, "pkgs/models/users/user.go", clerkUser)
	writeSeed(t, root, "pkgs/mongo/users.go", ownStore)
	if output := installClerk(t); !strings.Contains(output, "requires Name") {
		t.Errorf("the required field is not named:\n%s", output)
	}
	password := seedWholeProject(t, pages(), models.Mongo)
	writeSeed(t, password, "pkgs/models/users/user.go", clerkUser)
	writeSeed(t, password, "pkgs/mongo/users.go", ownStore)
	if plan, err := planFor(t, password); err != nil || strings.Join(plan.unfilled, ",") != "ClerkID,Name" {
		t.Errorf("a password can't fill in %v, %v", plan.unfilled, err)
	}
	for problem, model := range map[string]string{
		"ClerkID string": strings.Replace(clerkUser, "ClerkID ", "Other ", 1),
		"Email string":   strings.Replace(clerkUser, "omitempty,email", "required,email", 1),
		"omitempty":      strings.Replace(clerkUser, "omitempty,email", "email", 1),
	} {
		refused := seedWholeProject(t, pages(), models.Mongo)
		writeSeed(t, refused, "pkgs/models/users/user.go", model)
		writeSeed(t, refused, "pkgs/mongo/users.go", ownStore)
		before := snapshotOf(t, refused)
		if output, err := execute(t, "", "g", "auth", "--provider", "clerk"); err == nil || !strings.Contains(err.Error(), problem) {
			t.Errorf("%s: %v\n%s", problem, err, output)
		}
		checkUnchanged(t, before, snapshotOf(t, refused))
	}
}

func TestAnUnusualLayoutIsExplained(t *testing.T) {
	for name, layout := range map[string]string{
		"no head":       "templ Page(title string) {\n\t{ children... }\n}\n",
		"one-line head": "templ Page(title string) {\n\t<html>\n\t\t<head><title>{ title }</title></head>\n\t\t<body>{ children... }</body>\n\t</html>\n}\n",
	} {
		root := seedWholeProject(t, pages(), models.Mongo)
		layout = "package components\n\n" + layout
		writeSeed(t, root, "views/components/page.templ", layout)
		if output := installClerk(t); !strings.Contains(output, "@clerk()") {
			t.Errorf("%s: the step is not explained:\n%s", name, output)
		}
		if got := readSeed(t, root, "views/components/page.templ"); got != layout {
			t.Errorf("%s was changed:\n%s", name, got)
		}
	}
}

func TestAMovedAuthenticationTypeIsNotWrittenAgain(t *testing.T) {
	for _, provider := range []string{"password", "clerk"} {
		root := seedWholeProject(t, pages(), models.Mongo)
		installClerk(t)
		moved := readSeed(t, root, signInTypesFile)
		if err := os.Remove(filepath.Join(root, signInTypesFile)); err != nil {
			t.Fatal(err)
		}
		writeSeed(t, root, "types/signin.go", moved)
		before := snapshotOf(t, root)
		if output, err := execute(t, "", "g", "auth", "--provider", provider); err == nil || !strings.Contains(err.Error(), signInTypesFile) {
			t.Errorf("%s: %v\n%s", provider, err, output)
		}
		checkUnchanged(t, before, snapshotOf(t, root))
	}
}

func TestAFieldGivenToDepsByHandIsUsed(t *testing.T) {
	for _, provider := range []string{"password", "clerk"} {
		root := seedWholeProject(t, pages(), models.Mongo)
		types := readSeed(t, root, "types/types.go")
		writeSeed(t, root, "types/types.go", strings.Replace(types, "type Deps struct {\n", "type Deps struct {\n\tAuth Authentication\n", 1))
		if output, err := execute(t, "", "g", "auth", "--provider", provider); err == nil || !strings.Contains(err.Error(), "not compiled") {
			t.Errorf("%s: %v\n%s", provider, err, output)
		}
		if written := readSeed(t, root, signInTypesFile); !strings.Contains(written, "type Authentication struct") {
			t.Errorf("%s: the type is missing:\n%s", provider, written)
		}
		if deps := readSeed(t, root, "types/types.go"); strings.Count(deps, "Auth ") != 1 {
			t.Errorf("%s: the field was added again:\n%s", provider, deps)
		}
	}
}

func TestNewRoutesNeverBecomePublicBecauseATestHelperIsMissing(t *testing.T) {
	root := seedWholeProject(t, pages(), models.Mongo)
	installClerk(t)
	if err := os.Remove(filepath.Join(root, "types/typestest/authentication.go")); err != nil {
		t.Fatal(err)
	}
	for _, arguments := range [][]string{{"g", "handler", "report", "index"}, {"g", "resource", "invoice", "title:string!"}} {
		if _, err := execute(t, "", arguments...); err == nil || !strings.Contains(err.Error(), "fibril g auth --provider clerk") || strings.Contains(err.Error(), "--force") {
			t.Errorf("%v: got %v", arguments, err)
		}
	}
	if isFolder(root, "handlers", "report") || isFolder(root, "handlers", "invoice") {
		t.Error("something was written")
	}
	if output, err := execute(t, "", "g", "handler", "report", "index", "--skip-tests"); err != nil && !strings.Contains(err.Error(), "not compiled") {
		t.Fatalf("%v\n%s", err, output)
	}
	if routes := readSeed(t, root, "routers/report/routes.go"); !strings.Contains(routes, "Authentication.RequireUser") {
		t.Errorf("routes:\n%s", routes)
	}
	installClerk(t)
	if output, err := execute(t, "", "g", "handler", "order", "index"); err != nil && !strings.Contains(err.Error(), "not compiled") {
		t.Errorf("%v\n%s", err, output)
	}
}

func TestNewResourcesAskForASignedInUser(t *testing.T) {
	const requireUser = "router.middlewares.Authentication.RequireUser"
	for _, provider := range []string{"", "password", "clerk"} {
		root := seedWholeProject(t, pages(), models.Mongo)
		if provider != "" {
			if output, err := execute(t, "", "g", "auth", "--provider", provider); err == nil || !strings.Contains(err.Error(), "not compiled") {
				t.Fatalf("%v\n%s", err, output)
			}
		}
		for _, arguments := range [][]string{{"g", "resource", "invoice", "title:string!"}, {"g", "handler", "report", "index"}} {
			if output, err := execute(t, "", arguments...); err != nil && !strings.Contains(err.Error(), "not compiled") {
				t.Fatalf("%v\n%s", err, output)
			}
		}
		for _, name := range []string{"routers/invoice/routes.go", "routers/report/routes.go"} {
			routes := readSeed(t, root, name)
			if strings.Contains(routes, requireUser) != (provider != "") || strings.Contains(routes, "conventions.Public") != (provider == "") {
				t.Errorf("with %q, %s has:\n%s", provider, name, routes)
			}
		}
	}
}

func TestSignInListsItsPublicWritesOnce(t *testing.T) {
	const removed = "    \"POST /sign-up\",\n"
	root := seedWholeProject(t, []models.Format{models.HTML}, models.Mongo)
	before := readSeed(t, root, "fibril.json")
	if _, err := execute(t, "", "g", "auth", "--provider", "password", "--dry-run"); err != nil || readSeed(t, root, "fibril.json") != before {
		t.Fatalf("a dry run changed fibril.json: %v", err)
	}
	install := func(formats string) string {
		t.Helper()
		output, err := execute(t, "", "g", "auth", "--provider", "password")
		if err == nil || !strings.Contains(err.Error(), "not compiled") {
			t.Fatalf("%s: %v\n%s", formats, err, output)
		}
		return output
	}
	if output := install("html"); !strings.Contains(output, "fibril.json") {
		t.Errorf("the change isn't listed:\n%s", output)
	}
	listed := readSeed(t, root, "fibril.json")
	for _, entry := range []string{"POST /sign-up", "POST /sign-in", "POST /sign-out", "POST /forgot-password", "POST /reset-password"} {
		if !strings.Contains(listed, `"`+entry+`"`) {
			t.Errorf("%s is missing:\n%s", entry, listed)
		}
	}
	if strings.Contains(listed, "/refresh") || !strings.Contains(listed, removed) {
		t.Fatalf("listed:\n%s", listed)
	}
	writeSeed(t, root, "fibril.json", strings.Replace(listed, removed, "", 1))
	install("again")
	if strings.Contains(readSeed(t, root, "fibril.json"), "/sign-up") {
		t.Error("a removed entry came back")
	}
	writeSeed(t, root, "fibril.json", strings.Replace(listed, `"html"`, `"html", "json"`, 1))
	install("with tokens")
	if !strings.Contains(readSeed(t, root, "fibril.json"), `"POST /refresh"`) {
		t.Error("the route that refreshes tokens isn't listed")
	}
}

func TestSignInSaysWhichRoutesStayOpen(t *testing.T) {
	root := seedWholeProject(t, pages(), models.Mongo)
	for _, arguments := range [][]string{{"g", "resource", "invoice", "title:string!"}, {"g", "handler", "report", "index"}, {"g", "handler", "ping", "check"}} {
		if output, err := execute(t, "", arguments...); err != nil && !strings.Contains(err.Error(), "not compiled") {
			t.Fatalf("%v\n%s", err, output)
		}
	}
	_, output, _ := strings.Cut(installClerk(t), "Anyone can still change data")
	if !strings.Contains(output, "routers/invoice/routes.go\n") || !strings.Contains(output, "routers/ping/routes.go\n") || strings.Contains(output, "routers/report/routes.go") || strings.Contains(output, "authentication/routes.go") {
		t.Errorf("open routes:\n%s", output)
	}
	routes := readSeed(t, root, "routers/invoice/routes.go")
	partly := strings.Replace(strings.ReplaceAll(routes, `app.Use("/invoices", `, `app.Use("/invoices", router.middlewares.Logging.LogRequest, `), "conventions.Public, ", "", 1)
	writeSeed(t, root, "routers/invoice/routes.go", strings.Replace(partly, "router.handlers.Invoice.CreateInvoice", "router.middlewares.Authentication.RequireUser, router.handlers.Invoice.CreateInvoice", 1))
	if output := installClerk(t); !strings.Contains(output, "routers/invoice/routes.go\n") {
		t.Errorf("a file with one protected route isn't listed:\n%s", output)
	}
	writeSeed(t, root, "routers/invoice/routes.go", routes)
	writeSeed(t, root, "routers/invoice/admin.go", "package invoice\n\nfunc (router InvoiceRouter) admin(app fiber.Router) {\n\tapp.All(\"/admin\", conventions.Public, router.handlers.Invoice.CreateInvoice)\n}\n")
	if output := installClerk(t); !strings.Contains(output, "routers/invoice/admin.go\n") {
		t.Errorf("a route in another file isn't listed:\n%s", output)
	}
	for name, content := range map[string]string{
		"routers/hooks.go":               "package routers\n\nfunc hooks(app fiber.Router) {\n\tapp.Post(\"/hooks\", conventions.Public, receive)\n}\n",
		"routers/invoice/admin/admin.go": "package admin\n\nfunc hooks(app fiber.Router) {\n\tapp.Post(\"/hooks\", conventions.Public, receive)\n}\n",
		"routers/invoice/admin.go":       "package invoice\n\nfunc (router InvoiceRouter) admin(",
	} {
		writeSeed(t, root, name, content)
		if output := installClerk(t); !strings.Contains(output, name+"\n") {
			t.Errorf("%s isn't listed:\n%s", name, output)
		}
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	writeSeed(t, root, "routers/invoice/routes.go", strings.ReplaceAll(readSeed(t, root, "routers/invoice/routes.go"), "conventions.Public", "router.middlewares.Authentication.RequireUser"))
	if output := installClerk(t); strings.Contains(output, "routers/invoice/routes.go") || !strings.Contains(output, "routers/ping/routes.go") {
		t.Errorf("open routes after protecting one:\n%s", output)
	}
	writeSeed(t, root, "fibril.json", strings.Replace(readSeed(t, root, "fibril.json"), `"POST /webhooks/clerk"`, `"POST /webhooks/clerk", "POST /pings/:id/check"`, 1))
	if output := installClerk(t); strings.Contains(output, "Anyone can still change data") {
		t.Errorf("a route that is public on purpose is listed:\n%s", output)
	}
}
