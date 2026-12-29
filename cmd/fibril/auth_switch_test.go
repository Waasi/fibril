package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/waasi/fibril/pkgs/models"
)

const editedUser = "package users\n\nimport \"github.com/waasi/fibril/pkgs/data\"\n\ntype User struct {\n\tdata.Record `bson:\",inline\"`\n\tName string `json:\"name\" bson:\"name\"`\n\tEmail string `json:\"email\" bson:\"email\" validate:\"required,email\"`\n}\n"

var (
	otherProvider = map[string]string{passwordProvider: clerkProvider, clerkProvider: passwordProvider}
	projectShapes = map[string][]models.Format{"pages and JSON": {models.HTML, models.JSON}, "only pages": {models.HTML}, "only JSON": {models.JSON}}
)

func runAuth(t *testing.T, provider string, flags ...string) (string, error) {
	t.Helper()
	t.Setenv("GOPROXY", "off")
	return execute(t, "", append([]string{"g", "auth", "--provider", provider}, flags...)...)
}

func mustSignInWith(t *testing.T, provider string, flags ...string) string {
	t.Helper()
	output, err := runAuth(t, provider, flags...)
	if err == nil || !strings.Contains(err.Error(), "not compiled") && !strings.Contains(err.Error(), "run go mod tidy") {
		t.Fatalf("%s: %v\n%s", provider, err, output)
	}
	return output
}

func openSignIn(t *testing.T, formats []models.Format, provider string) string {
	t.Helper()
	root := seedWholeProject(t, formats, models.Mongo)
	writeSeed(t, root, ".env", "MONGO_DB=demo\nMINE=1\n")
	mustSignInWith(t, provider)
	return root
}

func relativeSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for name, content := range snapshotOf(t, root) {
		relative, err := filepath.Rel(root, name)
		if err != nil {
			t.Fatal(err)
		}
		if relative == "views/mailers/layout.templ" {
			content = strings.ReplaceAll(content, ">"+filepath.Base(root)+"<", ">demo<")
		}
		files[relative] = content
	}
	return files
}

func withoutMail(name, content string) string {
	if !slices.Contains([]string{"types/types.go", "cmd/server/main.go", "types/typestest/deps.go", ".env.example"}, name) {
		return content
	}
	words := strings.FieldsFunc(content, func(letter rune) bool { return unicode.IsSpace(letter) || strings.ContainsRune(",{}()", letter) })
	words = slices.DeleteFunc(words, func(word string) bool { return strings.Contains(strings.ToLower(word), "mail") })
	slices.Sort(words)
	return strings.Join(words, " ")
}

func expectRefusal(t *testing.T, root, provider, want string, flags ...string) {
	t.Helper()
	before := snapshotOf(t, root)
	if output, err := runAuth(t, provider, flags...); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("to %s %v: wanted %q, got %v\n%s", provider, flags, want, err, output)
	}
	checkUnchanged(t, before, snapshotOf(t, root))
}

func migrationsIn(files map[string]string) []string {
	var found []string
	for name := range files {
		if strings.HasPrefix(name, "pkgs/db/migrations/2") {
			_, after, _ := strings.Cut(filepath.Base(name), "_")
			found = append(found, strings.TrimSuffix(after, ".go"))
		}
	}
	slices.Sort(found)
	return found
}

func TestASwitchedProjectEqualsAFreshOne(t *testing.T) {
	for shape, formats := range projectShapes {
		for from, to := range otherProvider {
			t.Run(shape+" to "+to, func(t *testing.T) {
				fresh := relativeSnapshot(t, openSignIn(t, formats, to))
				root := openSignIn(t, formats, from)
				before := snapshotOf(t, root)
				if output, err := runAuth(t, to, "--dry-run"); err != nil || !strings.Contains(output, "delete") {
					t.Errorf("a dry run: %v\n%s", err, output)
				}
				checkUnchanged(t, before, snapshotOf(t, root))
				output := mustSignInWith(t, to)
				switched := relativeSnapshot(t, root)
				if migrations := migrationsIn(switched); !slices.Equal(migrations, []string{"switch_to_" + to}) {
					t.Errorf("migrations: %v", migrations)
				}
				for name, content := range fresh {
					isModel := to == passwordProvider && (strings.HasPrefix(name, "pkgs/models/users/") || strings.HasPrefix(name, "pkgs/mongo/users"))
					if withoutMail(name, switched[name]) == withoutMail(name, content) || name == ".env" || name == "fibril.lock.json" || isModel || strings.HasPrefix(name, "pkgs/db/migrations/") {
						continue
					}
					t.Errorf("%s isn't what a new project has:\n%s", name, switched[name])
				}
				for name := range switched {
					isMail := name == "cmd/server/mailer.go" || name == "views/mailers/layout.templ" || name == "views/mailers/layout.go"
					if _, isKnown := fresh[name]; !isKnown && !isMail && !strings.Contains(name, "switch_to_") {
						t.Errorf("%s was left behind", name)
					}
				}
				for _, want := range []string{"fibril db:migrate", "sign in again"} {
					if !strings.Contains(output, want) {
						t.Errorf("the output doesn't say %q:\n%s", want, output)
					}
				}
				after := snapshotOf(t, root)
				mustSignInWith(t, to)
				checkUnchanged(t, after, snapshotOf(t, root))
			})
		}
	}
}

func TestProvidersCanBeSwitchedAgainAndAgain(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	for range 2 {
		mustSignInWith(t, clerkProvider)
		mustSignInWith(t, passwordProvider)
	}
	if migrations := migrationsIn(relativeSnapshot(t, root)); !slices.Equal(migrations, []string{"switch_to_clerk", "switch_to_clerk_2", "switch_to_password", "switch_to_password_2"}) {
		t.Errorf("got %v", migrations)
	}
	mustSignInWith(t, clerkProvider)
	for name := range relativeSnapshot(t, root) {
		if strings.HasSuffix(name, "switch_to_clerk_3.go") {
			return
		}
	}
	t.Error("the third switch has no migration")
}

func TestSwitchingKeepsSecretsAndYourSettings(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, ".env.example", strings.Replace(readSeed(t, root, ".env.example"), "TOKEN_LIFETIME=15m", "TOKEN_LIFETIME=1h", 1))
	writeSeed(t, root, "handlers/home/links.go", "package home\n\nimport \"os\"\n\nvar address = os.Getenv(\"APP_URL\")\n")
	secrets := readSeed(t, root, ".env")
	output := mustSignInWith(t, clerkProvider)
	if after := readSeed(t, root, ".env"); !strings.HasPrefix(after, secrets) || !strings.Contains(after, "\nCLERK_SECRET_KEY=\n") {
		t.Errorf("the settings became:\n%s", after)
	}
	example := readSeed(t, root, ".env.example")
	for line, isKept := range map[string]bool{"APP_URL=http://localhost:3000": true, "TOKEN_LIFETIME=1h": true, "TOKEN_GRACE=10s": false, "TRUSTED_PROXIES=": false, "TOKEN_KEY=": false} {
		if strings.Contains(example, "\n"+line+"\n") != isKept {
			t.Errorf("%s should be kept: %t\n%s", line, isKept, example)
		}
	}
	_, unused, _ := strings.Cut(output, "Nothing reads these settings anymore")
	unused, _, _ = strings.Cut(unused, "\n\n")
	if !strings.Contains(unused, "TOKEN_KEY") || strings.Contains(unused, "APP_URL") || strings.Contains(unused, "MINE") {
		t.Errorf("unused settings: %s", unused)
	}
}

func TestSwitchingUpdatesOnlyItsOwnPublicWrites(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, "fibril.json", strings.Replace(readSeed(t, root, "fibril.json"), `"POST /refresh"`, `"POST /refresh", "POST /contact"`, 1))
	mustSignInWith(t, clerkProvider)
	config := readSeed(t, root, "fibril.json")
	for entry, isListed := range map[string]bool{"POST /contact": true, "POST /webhooks/clerk": true, "POST /sign-in": false, "POST /refresh": false} {
		if strings.Contains(config, `"`+entry+`"`) != isListed {
			t.Errorf("%s listed should be %t: %s", entry, isListed, config)
		}
	}
	mustSignInWith(t, passwordProvider)
	if config := readSeed(t, root, "fibril.json"); !strings.Contains(config, "POST /contact") || !strings.Contains(config, "POST /sign-in") || strings.Contains(config, "webhooks") {
		t.Errorf("back again: %s", config)
	}
}

func TestSwitchingAsksBeforeReplacingYourChanges(t *testing.T) {
	for name, test := range map[string]struct {
		from, file string
	}{
		"a file that changes":    {passwordProvider, "middlewares/authentication/new.go"},
		"a file that goes away":  {passwordProvider, "handlers/authentication/sign_in.go"},
		"a page that goes away":  {passwordProvider, "views/authentication/html.templ"},
		"a test that goes away":  {clerkProvider, "handlers/authentication/receive_webhook_test.go"},
		"a component of Clerk's": {clerkProvider, "views/components/clerk.templ"},
	} {
		t.Run(name, func(t *testing.T) {
			root := openSignIn(t, pages(), test.from)
			writeSeed(t, root, test.file, readSeed(t, root, test.file)+"\n\n")
			expectRefusal(t, root, otherProvider[test.from], test.file)
			mustSignInWith(t, otherProvider[test.from], "--force")
			if current, err := os.ReadFile(filepath.Join(root, test.file)); err == nil && strings.HasSuffix(string(current), "\n\n") {
				t.Errorf("--force left %s", test.file)
			}
		})
	}
	t.Run("a file both providers share", func(t *testing.T) {
		root := openSignIn(t, pages(), passwordProvider)
		edited := readSeed(t, root, "routers/authentication/new.go") + "\n\n"
		writeSeed(t, root, "routers/authentication/new.go", edited)
		mustSignInWith(t, clerkProvider)
		if readSeed(t, root, "routers/authentication/new.go") != edited {
			t.Error("the change is gone")
		}
	})
}

func TestSwitchingKeepsHowAccountsStart(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, accountFile, strings.Replace(readSeed(t, root, accountFile), "return User{}", "return User{Email: \"\"}", 1))
	mustSignInWith(t, clerkProvider)
	if account := readSeed(t, root, accountFile); !strings.Contains(account, `return User{Email: ""}`) || strings.Count(account, ") SetClerkUser(") != 1 || strings.Count(account, ") ClerkUser(") != 1 {
		t.Errorf("got:\n%s", account)
	}
}

func TestSwitchingRefusesToBreakYourCode(t *testing.T) {
	for name, test := range map[string]struct {
		from, file, source, want string
	}{
		"passwords in a handler": {passwordProvider, "handlers/home/own.go", "package home\n\nfunc own(deps types.Deps) any { return deps.Auth.Passwords }\n", "handlers/home/own.go uses Auth.Passwords"},
		"a limit":                {passwordProvider, "routers/home/own.go", "package home\n\nfunc (router HomeRouter) own() any { return router.middlewares.RateLimit.SignUpByAddress }\n", "routers/home/own.go uses middlewares.RateLimit"},
		"the reset email":        {passwordProvider, "handlers/home/own.go", "package home\n\nimport emails \"demo/views/mailers\"\n\nvar own = emails.SendResetPassword\n", "handlers/home/own.go uses mailers.SendResetPassword"},
		"a handler":              {passwordProvider, "routers/home/own.go", "package home\n\nfunc (router HomeRouter) own() any { return router.handlers.Authentication.ForgotPassword }\n", "uses Authentication.ForgotPassword"},
		"a helper":               {passwordProvider, "handlers/authentication/own.go", "package authentication\n\nvar own = renderProblems\n", "handlers/authentication/own.go uses renderProblems"},
		"a test":                 {clerkProvider, "handlers/home/own_test.go", "package home_test\n\nimport \"demo/types/typestest\"\n\nvar own = typestest.WithClerk\n", "handlers/home/own_test.go uses typestest.WithClerk"},
		"webhooks":               {clerkProvider, "handlers/home/own.go", "package home\n\nfunc own(deps types.Deps) any { return deps.Auth.Webhooks }\n", "uses Auth.Webhooks"},
	} {
		t.Run(name, func(t *testing.T) {
			root := openSignIn(t, pages(), test.from)
			writeSeed(t, root, test.file, test.source)
			expectRefusal(t, root, otherProvider[test.from], test.want)
			expectRefusal(t, root, otherProvider[test.from], test.want, "--force")
		})
	}
}

func TestSwitchingIgnoresNamesOfYourOwn(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, "handlers/home/own.go", "package home\n\ntype limits struct{ RateLimit, Passwords int }\n\nfunc refuse(UploadRateLimit limits) int { return UploadRateLimit.RateLimit + UploadRateLimit.Passwords }\n\nvar own = refuse(limits{})\n")
	writeSeed(t, root, "handlers/authentication/own.go", "package authentication\n\nfunc own() int { refuse := 1; return refuse }\n")
	mustSignInWith(t, clerkProvider)
}

func TestSwitchingRefusesNamesThatAreTaken(t *testing.T) {
	for name, test := range map[string]struct {
		to, file, source, want string
	}{
		"a file":     {clerkProvider, "handlers/authentication/receive_webhook.go", "package authentication\n", "handlers/authentication/receive_webhook.go"},
		"a function": {clerkProvider, "cmd/server/own.go", "package main\n\nfunc authorizedParties() {}\n", "cmd/server already declares authorizedParties"},
		"a constant": {passwordProvider, "pkgs/utils/own.go", "package utils\n\nconst SessionLifetime = 1\n", "pkgs/utils already declares SessionLifetime"},
		"a folder":   {passwordProvider, "middlewares/ratelimit/own.go", "package ratelimit\n", "middlewares/ratelimit"},
	} {
		t.Run(name, func(t *testing.T) {
			root := openSignIn(t, pages(), otherProvider[test.to])
			writeSeed(t, root, test.file, test.source)
			expectRefusal(t, root, test.to, test.want)
			expectRefusal(t, root, test.to, test.want, "--force")
		})
	}
}

func TestSwitchingToClerkNeedsAUserThatFits(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, "pkgs/models/users/types.go", editedUser)
	expectRefusal(t, root, clerkProvider, "ClerkID string")
	fitting := strings.Replace(strings.Replace(editedUser, "required,email", "omitempty,email", 1), "\tEmail", "\tClerkID string `json:\"clerkId\" bson:\"clerkId\"`\n\tEmail", 1)
	writeSeed(t, root, "pkgs/models/users/types.go", fitting)
	store := readSeed(t, root, "pkgs/mongo/users.go")
	writeSeed(t, root, "pkgs/mongo/users.go", store+"\nfunc own() {}\n")
	expectRefusal(t, root, clerkProvider, `EnsureUniqueIndexes(ctx, "email")`)
	writeSeed(t, root, "pkgs/mongo/users.go", store)
	mustSignInWith(t, clerkProvider)
	if readSeed(t, root, "pkgs/models/users/types.go") != fitting {
		t.Error("the User model changed")
	}
	if store := readSeed(t, root, "pkgs/mongo/users.go"); strings.Contains(store, `"email"`) || !strings.Contains(store, `"clerkId"`) {
		t.Errorf("the store still has a unique email:\n%s", store)
	}
}

func TestSwitchingToPasswordsNeedsAUserWithoutAClerkID(t *testing.T) {
	root := openSignIn(t, pages(), clerkProvider)
	user := readSeed(t, root, "pkgs/models/users/types.go")
	writeSeed(t, root, "pkgs/models/users/types.go", strings.Replace(user, "bson:\"clerkId\"`", "bson:\"clerkId\" validate:\"required\"`", 1))
	expectRefusal(t, root, passwordProvider, "ClerkID string `json:\"clerkId\" bson:\"clerkId\"`")
	writeSeed(t, root, "pkgs/models/users/types.go", user)
	mustSignInWith(t, passwordProvider)
	if readSeed(t, root, "pkgs/models/users/types.go") != user {
		t.Error("the User model changed")
	}
}

func TestSwitchingRemovesClerkFromTheLayout(t *testing.T) {
	root := openSignIn(t, pages(), clerkProvider)
	layout := readSeed(t, root, pageLayout)
	writeSeed(t, root, pageLayout, strings.Replace(layout, clerkComponent, "<b>"+clerkComponent+"</b>", 1))
	expectRefusal(t, root, passwordProvider, pageLayout)
	writeSeed(t, root, pageLayout, layout)
	writeSeed(t, root, "views/components/clerk_templ.go", "package components\n")
	mustSignInWith(t, passwordProvider)
	if strings.Contains(readSeed(t, root, pageLayout), clerkComponent) || isFile(root, "views/components/clerk_templ.go") || isFile(root, "views/components/clerk.templ") {
		t.Error("Clerk is still in the layout")
	}
}

func TestAMigrationKnowsTheCollectionOfTheUsers(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	for name, content := range relativeSnapshot(t, root) {
		if name == "pkgs/mongo/users.go" {
			writeSeed(t, root, name, strings.Replace(strings.Replace(content, `"users")`, `"people")`, 1), `EnsureUniqueIndexes(ctx, "email")`, `EnsureUniqueIndexes(ctx, "clerkId")`, 1))
		}
	}
	mustSignInWith(t, clerkProvider)
	for name, content := range relativeSnapshot(t, root) {
		if strings.HasSuffix(name, "_switch_to_clerk.go") && strings.Contains(content, `database.Collection("people"), "email"`) {
			return
		}
	}
	t.Error("the migration changes another collection")
}

func TestAnInterruptedSwitchCanBeFinished(t *testing.T) {
	for from, to := range otherProvider {
		whole := openSignIn(t, pages(), from)
		mustSignInWith(t, to)
		finished := relativeSnapshot(t, whole)
		root := openSignIn(t, pages(), from)
		blocked := map[string]string{passwordProvider: "handlers/authentication/sign_in.go", clerkProvider: "handlers/authentication/receive_webhook.go"}[from]
		folder := filepath.Join(root, filepath.Dir(blocked))
		content := readSeed(t, root, blocked)
		mustSignInWith(t, to)
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		writeSeed(t, root, blocked, content)
		types := openSignIn(t, pages(), from)
		installed := readSeed(t, types, signInTypesFile)
		t.Chdir(root)
		writeSeed(t, root, signInTypesFile, installed)
		mustSignInWith(t, to)
		resumed := relativeSnapshot(t, root)
		strip := func(files map[string]string) map[string]string {
			kept := maps.Clone(files)
			maps.DeleteFunc(kept, func(name, _ string) bool {
				return name == ".env" || name == "fibril.lock.json" || strings.HasPrefix(name, "pkgs/db/migrations/")
			})
			return kept
		}
		if !maps.Equal(strip(resumed), strip(finished)) || !slices.Equal(migrationsIn(resumed), migrationsIn(finished)) {
			t.Errorf("to %s: the second run left another project than a switch that wasn't interrupted: %v, %v", to, migrationsIn(resumed), migrationsIn(finished))
		}
	}
}
