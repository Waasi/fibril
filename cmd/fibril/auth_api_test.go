package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
)

const templTool = "\ntool github.com/a-h/templ/cmd/templ\n"

var apiProviders = []string{passwordProvider, clerkProvider}

func installAPI(t *testing.T, provider string) string {
	t.Helper()
	t.Setenv("GOPROXY", "off")
	output, err := execute(t, "", "g", "auth", "--provider", provider)
	if err == nil || !strings.Contains(err.Error(), "run go mod tidy") {
		t.Fatalf("%v\n%s", err, output)
	}
	return output
}

func setFormats(t *testing.T, root, formats string) {
	t.Helper()
	writeSeed(t, root, "fibril.json", strings.Replace(readSeed(t, root, "fibril.json"), "\"json\"\n", formats+"\n", 1))
}

func TestAPIsGetSignInWithoutPages(t *testing.T) {
	for _, provider := range apiProviders {
		for _, formats := range [][]models.Format{{models.JSON}, {models.JSON, models.XML}} {
			root := seedWholeProject(t, formats, models.Mongo)
			writeSeed(t, root, ".env", "MONGO_DB=demo\n")
			before := snapshotOf(t, root)
			if output, err := execute(t, "", "g", "auth", "--provider", provider, "--dry-run"); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
			checkUnchanged(t, before, snapshotOf(t, root))
			installAPI(t, provider)
			installed := snapshotOf(t, root)
			for name, content := range installed {
				if content == before[name] || strings.HasSuffix(name, "_test.go") {
					continue
				}
				for _, unwanted := range []string{"templ ", "conventions.HTML", "SetSessionCookie", "ShowSignIn", "clerkpage", "@clerk", "PUBLISHABLE_KEY", "ReadsCookie: ", `RequireUser("/`} {
					if strings.Contains(content, unwanted) || strings.HasSuffix(name, ".templ") {
						t.Errorf("%s: %s has %q", provider, name, unwanted)
					}
				}
			}
			if app := readSeed(t, root, "routers/app.go"); !strings.Contains(app, "shared.Authentication.Authenticate)") {
				t.Errorf("%s isn't connected:\n%s", provider, app)
			}
			installAPI(t, provider)
			checkUnchanged(t, installed, snapshotOf(t, root))
		}
	}
}

func TestSettingsOfAPIsAreTheOnesTheServerReads(t *testing.T) {
	for _, provider := range apiProviders {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
		installAPI(t, provider)
		server, example := readSeed(t, root, "cmd/server/authentication.go"), readSeed(t, root, ".env.example")
		for _, prefix := range []string{"APP_URL", "FRONTEND_URL", "TRUSTED_PROXIES", "TOKEN_KEY", "TOKEN_GRACE", "CLERK_ISSUER", "CLERK_SECRET_KEY", "CLERK_PUBLISHABLE_KEY", "CLERK_WEBHOOK_SECRET", "CLERK_AUTHORIZED_PARTIES"} {
			if isRead := strings.Contains(server, `"`+prefix+`"`); isRead != strings.Contains(example, "\n"+prefix+"=") {
				t.Errorf("%s: the server reads %s: %t\n%s", provider, prefix, isRead, example)
			}
		}
		if strings.Contains(example, "FRONTEND_URL=http://localhost:3000") || strings.Contains(example, "PARTIES=http://localhost:3000") {
			t.Errorf("%s: the pages would be at the address of the API:\n%s", provider, example)
		}
	}
}

func TestAPIsListTheirPublicWrites(t *testing.T) {
	for provider, want := range map[string]string{passwordProvider: "POST /refresh", clerkProvider: "POST /webhooks/clerk"} {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
		installAPI(t, provider)
		if config := readSeed(t, root, "fibril.json"); !strings.Contains(config, `"`+want+`"`) {
			t.Errorf("%s: %s", provider, config)
		}
	}
}

func TestSignInNeedsJSONOrPages(t *testing.T) {
	for name, change := range map[string]struct {
		formats []models.Format
		file    string
		want    string
	}{
		"only XML":             {[]models.Format{models.XML}, "", "html or json"},
		"HTML without templ":   {[]models.Format{models.HTML}, "go.mod", "templ"},
		"pages of other sites": {[]models.Format{models.HTML}, "middlewares/crossorigin", "crossorigin"},
	} {
		root := seedWholeProject(t, change.formats, models.Mongo)
		if change.file == "go.mod" {
			writeSeed(t, root, "go.mod", strings.Replace(readSeed(t, root, "go.mod"), "github.com/a-h/templ/cmd/templ", "example.com/other", 1))
		} else if change.file != "" {
			if err := os.RemoveAll(filepath.Join(root, change.file)); err != nil {
				t.Fatal(err)
			}
		}
		for _, provider := range apiProviders {
			before := snapshotOf(t, root)
			if output, err := execute(t, "", "g", "auth", "--provider", provider); err == nil || !strings.Contains(err.Error(), change.want) {
				t.Errorf("%s: %v\n%s", name, err, output)
			}
			checkUnchanged(t, before, snapshotOf(t, root))
		}
	}
}

func TestAPIsDoNotNeedTheCheckForOtherSites(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	if err := os.RemoveAll(filepath.Join(root, "middlewares/crossorigin")); err != nil {
		t.Fatal(err)
	}
	installAPI(t, passwordProvider)
}

func TestAnAPIThatGetsPagesLaterEqualsAProjectWithPages(t *testing.T) {
	for _, provider := range apiProviders {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
		installAPI(t, provider)
		setFormats(t, root, `"html", "json"`)
		writeSeed(t, root, "go.mod", readSeed(t, root, "go.mod")+templTool)
		output, err := execute(t, "", "g", "auth", "--provider", provider)
		if err == nil || !strings.Contains(err.Error(), "not compiled") {
			t.Fatalf("%v\n%s", err, output)
		}
		for setting, owner := range map[string]string{"Nothing reads FRONTEND_URL anymore": passwordProvider, "to CLERK_AUTHORIZED_PARTIES in .env": clerkProvider} {
			if strings.Contains(output, setting) != (provider == owner) {
				t.Errorf("%s: %q:\n%s", provider, setting, output)
			}
		}
		wanted := scaffold.Auth{Module: "demo", HTML: true, JSON: true, HTMLEmail: true}.Files
		if provider == clerkProvider {
			wanted = scaffold.ClerkAuth{Module: "demo", HTML: true}.Files
		}
		files, err := wanted()
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if !isFile(root, file.Path) || readSeed(t, root, file.Path) != string(file.Content) {
				t.Errorf("%s: %s isn't what a project with pages has", provider, file.Path)
			}
		}
	}
}

func TestPagesDoNotReplaceYourChangesToAnAPI(t *testing.T) {
	for provider, edited := range map[string]string{passwordProvider: "handlers/authentication/sign_in.go", clerkProvider: "middlewares/authentication/new.go"} {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
		installAPI(t, provider)
		setFormats(t, root, `"html", "json"`)
		writeSeed(t, root, "go.mod", readSeed(t, root, "go.mod")+templTool)
		writeSeed(t, root, edited, readSeed(t, root, edited)+"\nconst edited = true\n")
		before := snapshotOf(t, root)
		if output, err := execute(t, "", "g", "auth", "--provider", provider); err == nil || !strings.Contains(err.Error(), edited) || !strings.Contains(err.Error(), "--force") {
			t.Errorf("%s: %v\n%s", provider, err, output)
		}
		checkUnchanged(t, before, snapshotOf(t, root))
	}
}

func TestRemovingAFormatKeepsTheSignInYouHave(t *testing.T) {
	for _, provider := range apiProviders {
		root := seedWholeProject(t, pages(), models.Mongo)
		if output, err := execute(t, "", "g", "auth", "--provider", provider); err == nil || !strings.Contains(err.Error(), "not compiled") {
			t.Fatalf("%v\n%s", err, output)
		}
		config := readSeed(t, root, "fibril.json")
		for _, removed := range []string{"\"json\"", "\"html\""} {
			formats := strings.Replace(strings.Replace(config, "\"html\",\n    \"json\"", "\"html\", \"json\"", 1), removed, "\"xml\"", 1)
			writeSeed(t, root, "fibril.json", formats)
			before := snapshotOf(t, root)
			if output, err := execute(t, "", "g", "auth", "--provider", provider); err == nil || !strings.Contains(err.Error(), "not compiled") {
				t.Errorf("%s without %s: %v\n%s", provider, removed, err, output)
			}
			for name, content := range snapshotOf(t, root) {
				if strings.Contains(name, "uthentication") && before[name] != content {
					t.Errorf("%s without %s: %s changed", provider, removed, name)
				}
			}
		}
	}
}

func TestAnAPIWithTemplSendsHTMLEmails(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	installAPI(t, passwordProvider)
	if isFile(root, "views/mailers/reset_password.templ") {
		t.Fatal("a project without templ got a templ file")
	}
	writeSeed(t, root, "go.mod", readSeed(t, root, "go.mod")+templTool)
	output, err := execute(t, "", "g", "auth", "--provider", passwordProvider)
	if err == nil || !strings.Contains(err.Error(), "not compiled") || !isFile(root, "views/mailers/reset_password.templ") || isFile(root, "views/authentication/html.templ") {
		t.Fatalf("%v\n%s", err, output)
	}
	if email := readSeed(t, root, "views/mailers/reset_password.go"); !strings.Contains(email, "resetPasswordHTML(data)") {
		t.Errorf("nothing uses the page of the email:\n%s", email)
	}
}

func TestNamesThatAnAPIDoesNotNeedAreFree(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	writeSeed(t, root, "views/authentication/json.go", "package authentication\n")
	installAPI(t, clerkProvider)
	root = seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
	writeSeed(t, root, "views/authentication/json.go", "package authentication\n")
	if output, err := execute(t, "", "g", "auth", "--provider", passwordProvider); err == nil || !strings.Contains(err.Error(), "views/authentication already exists") {
		t.Errorf("%v\n%s", err, output)
	}
	if !slices.Contains(authFolders[passwordProvider], "views/authentication") {
		t.Error("the folder is no longer checked")
	}
}

func TestPagesWaitForASignInPage(t *testing.T) {
	for _, provider := range apiProviders {
		root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
		installAPI(t, provider)
		if output, err := execute(t, "", "g", "handler", "reports", "index"); err != nil {
			t.Fatalf("%s: an API: %v\n%s", provider, err, output)
		}
		withoutPages := snapshotOf(t, root)
		if output, err := execute(t, "", "g", "handler", "accounts", "index", "--formats", "html"); err == nil || !strings.Contains(err.Error(), "add html to the formats in fibril.json, run fibril g auth --provider "+provider) {
			t.Errorf("%s: a page in a project without html: %v\n%s", provider, err, output)
		}
		checkUnchanged(t, withoutPages, snapshotOf(t, root))
		setFormats(t, root, `"html", "json"`)
		writeSeed(t, root, "go.mod", readSeed(t, root, "go.mod")+templTool)
		before := snapshotOf(t, root)
		for _, arguments := range [][]string{{"g", "resource", "note", "title:string!"}, {"g", "handler", "accounts", "index"}} {
			if output, err := execute(t, "", arguments...); err == nil || !strings.Contains(err.Error(), "fibril g auth --provider "+provider) || strings.Contains(err.Error(), "fibril.json") {
				t.Errorf("%s: %v: %v\n%s", provider, arguments, err, output)
			}
			checkUnchanged(t, before, snapshotOf(t, root))
		}
		if output, err := execute(t, "", "g", "handler", "accounts", "index", "--formats", "json"); err != nil {
			t.Errorf("%s: a handler without a page: %v\n%s", provider, err, output)
		}
	}
}
