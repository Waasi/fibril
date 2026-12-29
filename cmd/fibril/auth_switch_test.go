package main

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/project"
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
	return execute(t, "", append([]string{"g", "auth", "--skip-check", "--provider", provider}, flags...)...)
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

func withoutName(root, name, content string) string {
	if name != "views/mailers/layout.templ" {
		return content
	}
	return strings.ReplaceAll(content, ">"+filepath.Base(root)+"<", ">demo<")
}

func relativeSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for name, content := range snapshotOf(t, root) {
		relative, err := filepath.Rel(root, name)
		if err != nil {
			t.Fatal(err)
		}
		files[relative] = withoutName(root, relative, content)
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

func TestSwitchingRefusesNamesThatAreTaken(t *testing.T) {
	for name, test := range map[string]struct {
		to, file, source, want string
	}{
		"a file":   {clerkProvider, "handlers/authentication/receive_webhook.go", "package authentication\n", "handlers/authentication/receive_webhook.go"},
		"a folder": {passwordProvider, "middlewares/ratelimit/own.go", "package ratelimit\n", "middlewares/ratelimit"},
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

func applied(t *testing.T, root string, plan authPlan) map[string]string {
	t.Helper()
	files := relativeSnapshot(t, root)
	for _, file := range plan.files {
		files[file.Path] = withoutName(root, file.Path, string(file.Content))
	}
	for _, name := range plan.change.removed {
		delete(files, name)
	}
	delete(files, ".env")
	for _, name := range slices.Collect(maps.Keys(files)) {
		if _, migration, isMigration := strings.Cut(name, "_switch_to_"); isMigration {
			delete(files, name)
			files["migration "+migration] = ""
		}
	}
	return files
}

func TestASwitchThatStoppedAnywhereCanBeFinished(t *testing.T) {
	for from, to := range otherProvider {
		root := openSignIn(t, pages(), from)
		found, err := project.Find(root)
		if err != nil {
			t.Fatal(err)
		}
		first, err := planAuth(found, to, false)
		if err != nil {
			t.Fatal(err)
		}
		want := applied(t, root, first)
		expectSame := func(step string) {
			t.Helper()
			again, err := planAuth(found, to, false)
			if err != nil || len(again.outdated) > 0 {
				t.Fatalf("to %s, stopped after %s: %v, %v", to, step, again.outdated, err)
			}
			if got := applied(t, root, again); !maps.Equal(got, want) {
				for name := range maps.All(got) {
					if got[name] != want[name] {
						t.Errorf("to %s, stopped after %s: %s differs", to, step, name)
					}
				}
			}
		}
		for _, file := range first.files {
			if file.Path != signInTypesFile {
				writeSeed(t, root, file.Path, string(file.Content))
				expectSame(file.Path)
			}
		}
		for _, name := range first.change.removed {
			if err := deleteFiles(root, []string{name}); err != nil {
				t.Fatal(err)
			}
			expectSame("deleting " + name)
		}
	}
}

func TestAFailedSwitchPutsEveryFileBack(t *testing.T) {
	for from, to := range otherProvider {
		root := openSignIn(t, pages(), from)
		writeSeed(t, root, "views/components/clerk_templ.go", "package components\n")
		before := snapshotOf(t, root)
		output, err := execute(t, "", "g", "auth", "--provider", to)
		if err == nil || !strings.Contains(err.Error(), "every file is back as it was") {
			t.Errorf("to %s: %v\n%s", to, err, output)
		}
		checkUnchanged(t, before, snapshotOf(t, root))
	}
}

func TestASwitchThatIsKeptIsExplainedEvenIfItFails(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, "handlers/generate.go", "package handlers\n\n//go:generate false\n")
	output, err := runAuth(t, clerkProvider)
	if err == nil || !strings.Contains(err.Error(), "go generate") {
		t.Errorf("got %v", err)
	}
	for _, want := range []string{"delete  handlers/authentication/sign_in.go", "fibril db:migrate", "TOKEN_KEY"} {
		if !strings.Contains(output, want) {
			t.Errorf("the output doesn't say %q:\n%s", want, output)
		}
	}
}

func TestAnEditedUserKeepsItsTestsInStepWithTheStore(t *testing.T) {
	fitting := strings.Replace(strings.Replace(editedUser, "required,email", "omitempty,email", 1), "\tEmail", "\tClerkID string `json:\"clerkId\" bson:\"clerkId\"`\n\tEmail", 1)
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, "pkgs/models/users/types.go", fitting)
	mustSignInWith(t, clerkProvider)
	if test := readSeed(t, root, "pkgs/mongo/users_test.go"); !strings.Contains(test, `"clerkId"`) || strings.Contains(test, `"email"`) {
		t.Errorf("the test of the store became:\n%s", test)
	}
	if sample := readSeed(t, root, "pkgs/models/users/userstest/new.go"); !strings.Contains(sample, "ClerkID:") {
		t.Errorf("the sample became:\n%s", sample)
	}
	edited := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, edited, "pkgs/models/users/types.go", fitting)
	test := readSeed(t, edited, "pkgs/mongo/users_test.go") + "\nfunc own() {}\n"
	writeSeed(t, edited, "pkgs/mongo/users_test.go", test)
	if output := mustSignInWith(t, clerkProvider); !strings.Contains(output, "You changed pkgs/mongo/users_test.go") || readSeed(t, edited, "pkgs/mongo/users_test.go") != test {
		t.Errorf("the edited test is not explained or was changed:\n%s", output)
	}
}

func TestRunningTheSameProviderAgainAllowsMovedFunctions(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	wiring := readSeed(t, root, "cmd/server/authentication.go")
	at := strings.Index(wiring, "func newTokenKeys(")
	if at < 0 {
		t.Fatal("the wiring has no newTokenKeys")
	}
	writeSeed(t, root, "cmd/server/authentication.go", wiring[:at])
	writeSeed(t, root, "cmd/server/tokens.go", "package main\n\n"+wiring[at:])
	before := snapshotOf(t, root)
	mustSignInWith(t, passwordProvider)
	checkUnchanged(t, before, snapshotOf(t, root))
}

func TestAnotherCheckoutInsideTheProjectDoesNotKeepSettings(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, ".claude/worktrees/copy/go.mod", "module demo\n")
	writeSeed(t, root, ".claude/worktrees/copy/own.go", "package demo\n\nconst own = \"TOKEN_KEY\"\n")
	writeSeed(t, root, ".github/workflows/ci.yml", "env:\n  TOKEN_GRACE: 5s\n")
	mustSignInWith(t, clerkProvider)
	if example := readSeed(t, root, ".env.example"); strings.Contains(example, "TOKEN_KEY=") || !strings.Contains(example, "TOKEN_GRACE=10s") {
		t.Errorf("got:\n%s", example)
	}
}

func TestTheMigrationNamesTheCollectionOfTheUsers(t *testing.T) {
	for from, to := range otherProvider {
		root := openSignIn(t, pages(), from)
		store := strings.Replace(readSeed(t, root, userStoreFile), `EnsureUniqueIndexes(ctx, "email")`, `EnsureUniqueIndexes(ctx, "clerkId")`, 1)
		writeSeed(t, root, userStoreFile, strings.Replace(store, `"users")`, "collectionName)", 1))
		expectRefusal(t, root, to, "can't read its name", "--force")
		writeSeed(t, root, userStoreFile, strings.Replace(store, `"users")`, "\n\t\t\"people\",\n\t)", 1))
		mustSignInWith(t, to)
		isNamed := func(name, content string) bool {
			return strings.Contains(name, "_switch_to_") && strings.Contains(content, `database.Collection("people")`)
		}
		found := false
		for name, content := range relativeSnapshot(t, root) {
			found = found || isNamed(name, content)
		}
		if !found {
			t.Errorf("the migration to %s changes another collection", to)
		}
	}
}

func TestAStoppedCheckPutsEveryFileBack(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	before := snapshotOf(t, root)
	stopped, stop := context.WithCancel(t.Context())
	stop()
	command := &cobra.Command{}
	command.SetContext(stopped)
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)
	err := generateAuth(command, authRequest{provider: clerkProvider, version: "v0.5.0"}, engine.Options{})
	if err == nil || !strings.Contains(err.Error(), "was stopped, so every file is back as it was") {
		t.Errorf("got %v", err)
	}
	checkUnchanged(t, before, snapshotOf(t, root))
}

func TestAStoppedCompilerIsNotBlamedOnYourCode(t *testing.T) {
	stopped, stop := context.WithCancel(t.Context())
	stop()
	killed := errors.New("the project wouldn't compile with it: signal: killed")
	if err := undone(stopped, clerkProvider, killed); strings.Contains(err.Error(), "compile") || !strings.Contains(err.Error(), "stopped") || !errors.Is(err, context.Canceled) {
		t.Errorf("a stopped switch: got %v", err)
	}
	if err := undone(t.Context(), clerkProvider, killed); !errors.Is(err, killed) || strings.Contains(err.Error(), "stopped") {
		t.Errorf("a failed switch: got %v", err)
	}
}

func TestAFailureOfYourOwnGeneratorIsNotCalledALostFile(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, "handlers/generate.go", "package handlers\n\n//go:generate false\n")
	before := snapshotOf(t, root)
	_, err := execute(t, "", "g", "auth", "--provider", clerkProvider)
	if err == nil || strings.Contains(err.Error(), "from git") || !strings.Contains(err.Error(), "every file is back as it was") || !strings.Contains(err.Error(), "fails without the switch too") {
		t.Errorf("got %v", err)
	}
	checkUnchanged(t, before, snapshotOf(t, root))
}

func TestOtherStoresKeepTheirUniqueEmail(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, "pkgs/mongo/invitations.go", "package mongo\n\nfunc (store InvitationStore) Accept(ctx context.Context, user users.User) error {\n\treturn store.EnsureUniqueIndexes(ctx, \"email\")\n}\n")
	mustSignInWith(t, clerkProvider)
}
