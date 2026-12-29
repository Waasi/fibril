package main

import (
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
)

const (
	serverFile    = "cmd/server/authentication.go"
	algorithmLine = "PASSWORD_ALGORITHM=argon2id\n"
	readsSetting  = `Algorithm: os.Getenv("PASSWORD_ALGORITHM")`
)

func openOlderSignIn(t *testing.T, formats ...models.Format) string {
	t.Helper()
	root := openSignIn(t, formats, passwordProvider)
	parts := scaffold.Auth{Module: "demo", OnlyArgon2id: true}
	for _, format := range formats {
		parts.HTML, parts.JSON = parts.HTML || format == models.HTML, parts.JSON || format == models.JSON
	}
	parts.HTMLEmail = parts.HTML
	files, err := parts.Files()
	if err != nil {
		t.Fatal(err)
	}
	writeSeed(t, root, serverFile, string(contentIn(files, serverFile)))
	for _, name := range []string{localSettings, exampleSettings} {
		writeSeed(t, root, name, strings.Replace(readSeed(t, root, name), algorithmLine, "", 1))
	}
	return root
}

func expectAlgorithm(t *testing.T, root string, isRead bool) {
	t.Helper()
	if server := readSeed(t, root, serverFile); strings.Contains(server, readsSetting) != isRead {
		t.Errorf("reads the setting: %v, want %v", !isRead, isRead)
	}
	for _, name := range []string{localSettings, exampleSettings} {
		if count := strings.Count(readSeed(t, root, name), "PASSWORD_ALGORITHM="); (count == 1) != isRead || count > 1 {
			t.Errorf("%s has the setting %d times", name, count)
		}
	}
}

func eachPart() map[string][]models.Format {
	return map[string][]models.Format{"pages": {models.HTML}, "both": pages(), "json": {models.JSON}}
}

func TestNewProjectsChooseHowPasswordsAreHashed(t *testing.T) {
	for _, formats := range eachPart() {
		expectAlgorithm(t, openSignIn(t, formats, passwordProvider), true)
	}
}

func TestOlderProjectsGetTheAlgorithmWhenTheCommandRunsAgain(t *testing.T) {
	for name, formats := range eachPart() {
		root := openOlderSignIn(t, formats...)
		before := snapshotOf(t, root)
		if output, err := runAuth(t, passwordProvider, "--dry-run"); err != nil || !strings.Contains(output, serverFile) {
			t.Errorf("%s: %v\n%s", name, err, output)
		}
		checkUnchanged(t, before, snapshotOf(t, root))
		if output := mustSignInWith(t, passwordProvider); strings.Contains(output, readsSetting) {
			t.Errorf("%s: a file that was updated is explained:\n%s", name, output)
		}
		expectAlgorithm(t, root, true)
		updated := snapshotOf(t, root)
		mustSignInWith(t, passwordProvider)
		checkUnchanged(t, updated, snapshotOf(t, root))
	}
}

func TestAnEditedServerIsToldHowToReadTheAlgorithm(t *testing.T) {
	root := openOlderSignIn(t, models.HTML)
	edited := readSeed(t, root, serverFile) + "\nfunc own() {}\n"
	writeSeed(t, root, serverFile, edited)
	for range 2 {
		if output := mustSignInWith(t, passwordProvider); !strings.Contains(output, readsSetting) || !strings.Contains(output, "log.Fatalf(\"PASSWORD_ALGORITHM: ") || !strings.Contains(output, `import "errors"`) {
			t.Errorf("the line, its error or an import is missing:\n%s", output)
		}
		expectAlgorithm(t, root, false)
	}
	if readSeed(t, root, serverFile) != edited {
		t.Error("an edited file was changed")
	}
	writeSeed(t, root, serverFile, strings.Replace(edited, "SessionLifetime: utils.SessionLifetime}", "SessionLifetime: utils.SessionLifetime, "+readsSetting+"}", 1))
	if output := mustSignInWith(t, passwordProvider); strings.Contains(output, readsSetting) {
		t.Errorf("a line that is there is asked for:\n%s", output)
	}
	expectAlgorithm(t, root, true)
}

func TestForceReplacesAnEditedServerAndAddsTheAlgorithm(t *testing.T) {
	root := openOlderSignIn(t, pages()...)
	writeSeed(t, root, serverFile, readSeed(t, root, serverFile)+"\nfunc own() {}\n")
	if output := mustSignInWith(t, passwordProvider, "--force"); strings.Contains(output, readsSetting) {
		t.Errorf("a file that was replaced is explained:\n%s", output)
	}
	expectAlgorithm(t, root, true)
}

func TestACurrentServerThatWasEditedKeepsItsAlgorithm(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	writeSeed(t, root, serverFile, readSeed(t, root, serverFile)+"\nfunc own() {}\n")
	before := snapshotOf(t, root)
	if output := mustSignInWith(t, passwordProvider); strings.Contains(output, readsSetting) {
		t.Errorf("a line that is there is asked for:\n%s", output)
	}
	checkUnchanged(t, before, snapshotOf(t, root))
}

func TestOlderProjectsGetOtherPartsWithoutForce(t *testing.T) {
	for name, formats := range map[string][]models.Format{"only pages": {models.HTML}, "only JSON": {models.JSON}} {
		root := openOlderSignIn(t, formats...)
		addJSON(t, root)
		if name == "only JSON" {
			writeSeed(t, root, "go.mod", readSeed(t, root, "go.mod")+templTool)
		}
		mustSignInWith(t, passwordProvider)
		expectAlgorithm(t, root, true)
		if server := readSeed(t, root, serverFile); !strings.Contains(server, "newTokenKeys(") || !strings.Contains(server, `"APP_URL"`) {
			t.Errorf("%s: the server was not updated:\n%s", name, server)
		}
	}
}

func TestOlderProjectsSwitchToClerkWithoutForce(t *testing.T) {
	root := openOlderSignIn(t, pages()...)
	mustSignInWith(t, clerkProvider)
	expectAlgorithm(t, root, false)
	mustSignInWith(t, passwordProvider)
	expectAlgorithm(t, root, true)
}

func TestSwitchingToClerkRemovesTheAlgorithmFromTheExample(t *testing.T) {
	root := openSignIn(t, pages(), passwordProvider)
	mustSignInWith(t, clerkProvider)
	if strings.Contains(readSeed(t, root, exampleSettings), "PASSWORD_ALGORITHM") || !strings.Contains(readSeed(t, root, localSettings), algorithmLine) {
		t.Error("the setting should only stay in .env")
	}
}

func TestOnlyPasswordsNeedTheNewerFibril(t *testing.T) {
	for provider, isRefused := range map[string]bool{passwordProvider: true, clerkProvider: false} {
		root := seedWholeProject(t, pages(), models.Mongo)
		writeSeed(t, root, "go.mod", strings.Replace(readSeed(t, root, "go.mod"), neverReleased, "v0.5.0", 1))
		err := generateAuth(newRootCommand(), authRequest{provider: provider, version: "v0.6.0"}, engine.Options{DryRun: true})
		if (err != nil && strings.Contains(err.Error(), "@v0.6.0")) != isRefused {
			t.Errorf("%s: got %v", provider, err)
		}
	}
}
