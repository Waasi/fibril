package main

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
)

const (
	ownUser  = "package users\n\ntype User struct {\n\tName string `bson:\"name\" validate:\"required\"`\n\tEmail string `bson:\"email\" validate:\"required,email\"`\n\tNick string `bson:\"nick\"`\n}\n"
	ownStore = "package mongo\n\ntype UserStore struct{}\n\nfunc NewUserStore() UserStore { return UserStore{} }\n"
)

func pages() []models.Format { return []models.Format{models.HTML, models.JSON} }

func installAuth(t *testing.T) string {
	t.Helper()
	output, err := execute(t, "", "g", "auth", "--provider", "password")
	if err == nil || !strings.Contains(err.Error(), "not compiled") {
		t.Fatalf("%v\n%s", err, output)
	}
	return output
}

func snapshotOf(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(name)
		files[name] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func checkUnchanged(t *testing.T, before, after map[string]string) {
	t.Helper()
	for name, content := range after {
		if before[name] != content {
			t.Errorf("%s changed:\n%s", name, content)
		}
	}
	if len(before) != len(after) {
		t.Errorf("%d files became %d", len(before), len(after))
	}
}

func planFor(t *testing.T, root string) (authPlan, error) {
	t.Helper()
	found, err := project.Find(root)
	if err != nil {
		t.Fatal(err)
	}
	return planAuth(found, passwordProvider)
}

func TestSignInIsWrittenAndConnectedOnce(t *testing.T) {
	root := seedWholeProject(t, pages(), models.Mongo)
	writeSeed(t, root, ".env", "MONGO_DB=demo\nAPP_URL=http://localhost:4000\n")
	installAuth(t)
	for file, wanted := range map[string][]string{
		"types/types.go":                   {"Auth Authentication", "Mailer mail.Mailer"},
		"cmd/server/main.go":               {"Auth: newAuthentication(database)", "Mailer: newMailer()"},
		"cmd/migrate/main.go":              {".AfterUp(createAuthenticationIndexes)"},
		"routers/app.go":                   {"shared.Authentication.Authenticate)"},
		"types/typestest/deps.go":          {"withAuthentication(types.Deps{", "mailtest.New()"},
		".env.example":                     {"APP_URL=http://localhost:3000\n", "TRUSTED_PROXIES=\n", "MAILER=console\n"},
		".env":                             {"APP_URL=http://localhost:4000\n", "TRUSTED_PROXIES=\n"},
		"pkgs/models/users/types.go":       {"type User struct"},
		"pkgs/models/users/account.go":     {"func NewAccount("},
		"views/mailers/layout.templ":       {"templ layout("},
		"handlers/authentication/new.go":   {"func New("},
		"routers/authentication/routes.go": {"limits.SignUpByAddress, router.handlers.Authentication.SignUp)"},
	} {
		content := readSeed(t, root, file)
		for _, want := range wanted {
			if strings.Count(content, want) != 1 {
				t.Errorf("%s should have %q once:\n%s", file, want, content)
			}
		}
	}
	if strings.Contains(readSeed(t, root, ".env"), "localhost:3000") {
		t.Error("your own APP_URL was replaced")
	}
	before := snapshotOf(t, root)
	installAuth(t)
	checkUnchanged(t, before, snapshotOf(t, root))
	if plan, err := planFor(t, root); err != nil || len(plan.manual) != 0 || len(plan.unfilled) != 0 {
		t.Errorf("a second time: %+v, %v", plan.manual, err)
	}
}

func TestSignInForAPIsNeedsJSON(t *testing.T) {
	for _, hasJSON := range []bool{false, true} {
		formats := pages()
		if !hasJSON {
			formats = []models.Format{models.HTML}
		}
		root := seedWholeProject(t, formats, models.Mongo)
		writeSeed(t, root, ".env", "MONGO_DB=demo\n")
		installAuth(t)
		if isFile(root, "handlers/authentication/refresh.go") != hasJSON || strings.Contains(readSeed(t, root, ".env.example"), "\nTOKEN_KEY=\nTOKEN_ALGORITHM=hs256\n") != hasJSON {
			t.Errorf("with JSON %t:\n%s", hasJSON, readSeed(t, root, ".env.example"))
		}
		_, after, _ := strings.Cut(readSeed(t, root, ".env"), "\nTOKEN_KEY=")
		encoded, _, _ := strings.Cut(after, "\n")
		if key, err := base64.StdEncoding.DecodeString(encoded); err != nil || (len(key) == tokenKeyLength) != hasJSON {
			t.Errorf("with JSON %t: %d bytes, %v", hasJSON, len(key), err)
		}
	}
}

func addJSON(t *testing.T, root string) {
	t.Helper()
	writeSeed(t, root, "fibril.json", `{"formats": ["html", "json"], "db": "mongo"}`)
}

func TestAProjectThatGetsJSONLaterGetsTokens(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.HTML}, models.Mongo)
	installAuth(t)
	const limits = "middlewares/ratelimit/new.go"
	own := strings.Replace(readSeed(t, root, limits), "100", "200", 1)
	writeSeed(t, root, limits, own)
	addJSON(t, root)
	installAuth(t)
	files, err := scaffold.Auth{Module: "demo", JSON: true}.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		want := string(file.Content)
		if file.Path == limits {
			want = own
		}
		if content := readSeed(t, root, file.Path); content != want {
			t.Errorf("%s was not updated:\n%s", file.Path, content)
		}
	}
	handler := "handlers/authentication/sign_in.go"
	edited := readSeed(t, root, handler) + "\nconst edited = true\n"
	writeSeed(t, root, handler, edited)
	installAuth(t)
	if readSeed(t, root, handler) != edited {
		t.Error("your changes were replaced")
	}
}

func TestTokensDoNotReplaceYourChanges(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.HTML}, models.Mongo)
	installAuth(t)
	addJSON(t, root)
	handler := "handlers/authentication/sign_in.go"
	writeSeed(t, root, handler, readSeed(t, root, handler)+"\nconst edited = true\n")
	const limits = "middlewares/ratelimit/new.go"
	own := strings.Replace(readSeed(t, root, limits), "100", "200", 1)
	writeSeed(t, root, limits, own)
	before := snapshotOf(t, root)
	if output, err := execute(t, "", "g", "auth", "--provider", "password"); err == nil || !strings.Contains(err.Error(), handler) || !strings.Contains(err.Error(), "--force") {
		t.Errorf("%v\n%s", err, output)
	}
	checkUnchanged(t, before, snapshotOf(t, root))
	if output, err := execute(t, "", "g", "auth", "--provider", "password", "--force"); err == nil || !strings.Contains(err.Error(), "not compiled") {
		t.Errorf("%v\n%s", err, output)
	}
	if strings.Contains(readSeed(t, root, handler), "edited") || !strings.Contains(readSeed(t, root, handler), "wantsTokens") {
		t.Error("--force kept the old file")
	}
	if readSeed(t, root, limits) != own {
		t.Error("--force replaced a file that the message didn't name")
	}
}

func TestForceKeepsChangesThatTokensDoNotNeed(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.HTML}, models.Mongo)
	installAuth(t)
	addJSON(t, root)
	const limits = "middlewares/ratelimit/new.go"
	own := strings.Replace(readSeed(t, root, limits), "100", "200", 1)
	writeSeed(t, root, limits, own)
	if output, err := execute(t, "", "g", "auth", "--provider", "password", "--force"); err == nil || !strings.Contains(err.Error(), "not compiled") {
		t.Errorf("%v\n%s", err, output)
	}
	if readSeed(t, root, limits) != own {
		t.Error("--force replaced a file without naming it")
	}
	if !strings.Contains(readSeed(t, root, "handlers/authentication/sign_in.go"), "wantsTokens") {
		t.Error("the tokens were not added")
	}
}

func TestTokensNoticeYourOwnJSONViews(t *testing.T) {
	root := seedWholeProject(t, []models.Format{models.HTML}, models.Mongo)
	installAuth(t)
	addJSON(t, root)
	const views = "views/authentication/json.go"
	writeSeed(t, root, views, "package authentication\n\nfunc ChangePasswordJSON() any { return nil }\n")
	before := snapshotOf(t, root)
	if output, err := execute(t, "", "g", "auth", "--provider", "password"); err == nil || !strings.Contains(err.Error(), views) || !strings.Contains(err.Error(), "--force") {
		t.Errorf("%v\n%s", err, output)
	}
	checkUnchanged(t, before, snapshotOf(t, root))
}

func TestADryRunOfSignInWritesNothing(t *testing.T) {
	root := seedWholeProject(t, pages(), models.Mongo)
	before := snapshotOf(t, root)
	if output, err := execute(t, "", "g", "auth", "--provider", "password", "--dry-run"); err != nil || !strings.Contains(output, "handlers/authentication/sign_in.go") {
		t.Errorf("%v\n%s", err, output)
	}
	checkUnchanged(t, before, snapshotOf(t, root))
}

func TestSignInUsesYourUserModel(t *testing.T) {
	root := seedWholeProject(t, pages(), models.Mongo)
	writeSeed(t, root, "pkgs/models/users/user.go", ownUser)
	writeSeed(t, root, "pkgs/mongo/users.go", ownStore)
	plan, err := planFor(t, root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(plan.unfilled, ",") != "Name" {
		t.Errorf("fields to fill: %v", plan.unfilled)
	}
	for _, file := range plan.files {
		if file.Path == "pkgs/models/users/types.go" || file.Path == "pkgs/mongo/users.go" {
			t.Errorf("%s would be written over your model", file.Path)
		}
	}
	installAuth(t)
	if again, err := planFor(t, root); err != nil || len(again.unfilled) != 0 {
		t.Errorf("a second time asks for %v, %v", again.unfilled, err)
	}
}

func TestSignInExplainsWhatItCannotDo(t *testing.T) {
	seed := func(files map[string]string) func(*testing.T, string) {
		return func(t *testing.T, root string) {
			for name, content := range files {
				writeSeed(t, root, name, content)
			}
		}
	}
	for name, test := range map[string]struct {
		formats  []models.Format
		database models.Database
		prepare  func(t *testing.T, root string)
		provider string
		want     string
	}{
		"no provider":      {pages(), models.Mongo, nil, "", "--provider password"},
		"another provider": {pages(), models.Mongo, nil, "magic", `"magic"`},
		"no database":      {pages(), models.NoDatabase, nil, passwordProvider, "database"},
		"no pages":         {[]models.Format{models.JSON}, models.Mongo, nil, passwordProvider, "needs html"},
		"no protection from other sites": {pages(), models.Mongo, func(t *testing.T, root string) {
			if err := os.RemoveAll(filepath.Join(root, "middlewares/crossorigin")); err != nil {
				t.Fatal(err)
			}
		}, passwordProvider, "middlewares/crossorigin"},
		"handlers of your own":         {pages(), models.Mongo, seed(map[string]string{"handlers/authentication/own.go": "package authentication\n"}), passwordProvider, "handlers/authentication already exists"},
		"an email of your own":         {pages(), models.Mongo, seed(map[string]string{"views/mailers/own.go": "package mailers\n\ntype ResetPassword struct{}\n"}), passwordProvider, "ResetPassword"},
		"a user without email":         {pages(), models.Mongo, seed(map[string]string{"pkgs/models/users/user.go": strings.ReplaceAll(ownUser, "Email", "Login")}), passwordProvider, "Email string"},
		"an email key changed":         {pages(), models.Mongo, seed(map[string]string{"pkgs/models/users/user.go": strings.Replace(ownUser, `bson:"email"`, `bson:"mail"`, 1)}), passwordProvider, "Email string"},
		"a user without store":         {pages(), models.Mongo, seed(map[string]string{"pkgs/models/users/user.go": ownUser}), passwordProvider, "NewUserStore"},
		"no user in its folder":        {pages(), models.Mongo, seed(map[string]string{"pkgs/models/users/user.go": "package users\n"}), passwordProvider, "User struct"},
		"an account file of your own":  {pages(), models.Mongo, seed(map[string]string{"pkgs/models/users/user.go": ownUser, "pkgs/mongo/users.go": ownStore, "pkgs/models/users/account.go": "package users\n"}), passwordProvider, "pkgs/models/users/account.go already exists"},
		"a function of your own":       {pages(), models.Mongo, seed(map[string]string{"cmd/server/sign_in.go": "package main\n\nfunc newAuthentication() {}\n"}), passwordProvider, "cmd/server already declares newAuthentication"},
		"a sign-in helper of your own": {pages(), models.Mongo, seed(map[string]string{"types/typestest/own.go": "package typestest\n\nfunc SignInAs() {}\n"}), passwordProvider, "types/typestest already declares SignInAs"},
		"signed-in deps of your own":   {pages(), models.Mongo, seed(map[string]string{"types/typestest/own.go": "package typestest\n\nfunc NewSignedInDeps() {}\n"}), clerkProvider, "types/typestest already declares NewSignedInDeps"},
		"another Auth":                 {pages(), models.Mongo, seed(map[string]string{"types/types.go": "package types\n\ntype Deps struct {\n\tAuth string\n}\n"}), passwordProvider, "Auth"},
	} {
		t.Run(name, func(t *testing.T) {
			root := seedWholeProject(t, test.formats, test.database)
			if test.prepare != nil {
				test.prepare(t, root)
			}
			before := snapshotOf(t, root)
			if output, err := execute(t, "", "g", "auth", "--provider", test.provider); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v\n%s", err, output)
			}
			checkUnchanged(t, before, snapshotOf(t, root))
		})
	}
}

func TestUnusualWiringOfSignInIsExplained(t *testing.T) {
	root := seedWholeProject(t, pages(), models.Mongo)
	writeSeed(t, root, "cmd/server/main.go", "package main\n\nfunc main() { serve(buildDeps()) }\n")
	writeSeed(t, root, "cmd/migrate/main.go", "package main\n\nfunc main() { migrate() }\n")
	writeSeed(t, root, "routers/app.go", "package routers\n\nfunc NewApp() { build() }\n")
	writeSeed(t, root, "types/typestest/deps.go", "package typestest\n\nfunc NewDeps() types.Deps { return build() }\n")
	plan, err := planFor(t, root)
	if err != nil {
		t.Fatal(err)
	}
	explained := strings.Join(plan.manual, "\n")
	for _, want := range []string{"Auth: newAuthentication(database),", ".AfterUp(createAuthenticationIndexes)", "shared.Authentication.Authenticate", "withAuthentication(types.Deps{...})", "Mailer: newMailer(),"} {
		if !strings.Contains(explained, want) {
			t.Errorf("%q is not explained:\n%s", want, explained)
		}
	}
}

func TestPagesAddedToAProjectLaterGetWhatTheyNeed(t *testing.T) {
	for name, forgotten := range map[string][]string{
		"HTML added later":   nil,
		"without shared app": {"routers/app.go", "types/typestest", "views/errorpages"},
	} {
		t.Run(name, func(t *testing.T) {
			root := seedWholeProject(t, []models.Format{models.JSON}, models.Mongo)
			for _, file := range forgotten {
				if err := os.RemoveAll(filepath.Join(root, file)); err != nil {
					t.Fatal(err)
				}
			}
			writeSeed(t, root, "fibril.json", `{"formats": ["html", "json"], "db": "mongo"}`)
			writeSeed(t, root, "go.mod", readSeed(t, root, "go.mod")+"\ntool github.com/a-h/templ/cmd/templ\n")
			output := installAuth(t)
			for file, want := range map[string]string{
				"views/components/page.templ":   "templ Page(",
				"views/errorpages/html.templ":   "ShowHTML(",
				"routers/app.go":                "shared.Authentication.Authenticate)",
				"types/typestest/deps.go":       "withAuthentication(types.Deps{",
				"views/authentication/types.go": "package authentication",
			} {
				if !isFile(root, file) || strings.Count(readSeed(t, root, file), want) != 1 {
					t.Errorf("%s should have %q once\n%s", file, want, output)
				}
			}
			if app := readSeed(t, root, "routers/app.go"); !strings.Contains(app, "errorpages.ShowHTML(data)") {
				t.Errorf("errors have no page:\n%s", app)
			}
			before := snapshotOf(t, root)
			installAuth(t)
			checkUnchanged(t, before, snapshotOf(t, root))
		})
	}
}

func TestSignInUsesTheDatabaseOfTheServer(t *testing.T) {
	root := seedWholeProject(t, pages(), models.Mongo)
	writeSeed(t, root, "cmd/server/main.go", strings.ReplaceAll(readSeed(t, root, "cmd/server/main.go"), "database", "connection"))
	installAuth(t)
	if server := readSeed(t, root, "cmd/server/main.go"); !strings.Contains(server, "newAuthentication(connection)") {
		t.Errorf("wrong database:\n%s", server)
	}
}

func TestProjectsWithoutTheSignInPackagesAreRefused(t *testing.T) {
	root := seedWholeProject(t, pages(), models.Mongo)
	writeSeed(t, root, "go.mod", "module demo\n\ngo 1.27.5\n\nrequire github.com/waasi/fibril v0.4.0\n")
	before := snapshotOf(t, root)
	err := generateAuth(newRootCommand(), authRequest{provider: passwordProvider, version: "v0.5.0"}, engine.Options{})
	if !errors.Is(err, project.ErrOldFibril) {
		t.Errorf("got %v", err)
	}
	checkUnchanged(t, before, snapshotOf(t, root))
}
