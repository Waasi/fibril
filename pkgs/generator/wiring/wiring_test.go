package wiring_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
)

const (
	freshTypes = `package types

import "context"

type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	Pinger Pinger
	Models Models
}
`
	freshServer = `package main

import (
	"log"

	"demo/types"
)

func main() {
	deps := types.Deps{Pinger: heartbeat.New()}
	log.Print(deps)
}
`
	freshMailer = `package main

import "os"

func other() {
	switch os.Args[0] {
	case "ses":
	}
}

func newMailer() mail.Mailer {
	switch adapter := os.Getenv("MAILER"); adapter {
	case "", "console":
		return console.New(os.Stdout)
	default:
		return nil
	}
}
`
)

var mailer = wiring.Dependency{Name: "Mailer", Type: "Mailer", Import: "example.com/lib/mail"}

func check(t *testing.T, name, got string, err error, wanted ...string) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: %v", name, err)
	}
	for _, text := range wanted {
		if strings.Count(got, text) != 1 {
			t.Errorf("%s: %q is there %d times in:\n%s", name, text, strings.Count(got, text), got)
		}
	}
}

func TestADependencyIsDeclaredOnce(t *testing.T) {
	for name, source := range map[string]string{
		"fresh":          freshTypes,
		"no imports":     "package types\n\ntype Deps struct {\n\tPinger Pinger\n}\n",
		"empty":          "package types\n\ntype Deps struct{}\n",
		"on one line":    "package types\n\ntype Deps struct{ Pinger Pinger }\n",
		"with a comment": "package types\n\n// Deps is what handlers need.\ntype Deps struct {\n\tPinger Pinger // pings\n}\n",
		"already there":  "package types\n\nimport \"example.com/lib/mail\"\n\ntype Deps struct {\n\tMailer mail.Mailer\n}\n",
	} {
		declared, err := wiring.Declare([]byte(source), mailer)
		check(t, name, string(declared), err, "mail.Mailer\n", `"example.com/lib/mail"`)
		again, err := wiring.Declare(declared, mailer)
		if err != nil || string(again) != string(declared) {
			t.Errorf("%s: a second time: %v\n%s", name, err, again)
		}
		if strings.Contains(source, "//") && strings.Count(string(declared), "//") != strings.Count(source, "//") {
			t.Errorf("%s lost a comment:\n%s", name, declared)
		}
		if isDeclared, err := wiring.IsDeclared(declared, mailer); err != nil || !isDeclared {
			t.Errorf("%s: declared %v, %v", name, isDeclared, err)
		}
	}
	if isDeclared, err := wiring.IsDeclared([]byte(freshTypes), mailer); err != nil || isDeclared {
		t.Errorf("fresh: declared %v, %v", isDeclared, err)
	}
}

func TestAnAliasedImportIsTheSameDependency(t *testing.T) {
	source := "package types\n\nimport email \"example.com/lib/mail\"\n\ntype Deps struct {\n\tMailer email.Mailer\n}\n"
	if got, err := wiring.Declare([]byte(source), mailer); err != nil || string(got) != source {
		t.Errorf("got %v\n%s", err, got)
	}
}

func TestADependencyOfAnotherTypeIsAConflict(t *testing.T) {
	for name, source := range map[string]string{
		"own interface":   "package types\n\ntype Mailer interface{}\n\ntype Deps struct {\n\tMailer Mailer\n}\n",
		"other package":   "package types\n\nimport \"example.com/other/mail\"\n\ntype Deps struct {\n\tMailer mail.Mailer\n}\n",
		"other type":      "package types\n\nimport \"example.com/lib/mail\"\n\ntype Deps struct {\n\tMailer mail.Message\n}\n",
		"pointer":         "package types\n\nimport \"example.com/lib/mail\"\n\ntype Deps struct {\n\tMailer *mail.Mailer\n}\n",
		"one of two":      "package types\n\ntype Deps struct {\n\tPrimary, Mailer Mailer\n}\n",
		"taken by import": "package types\n\nimport \"net/mail\"\n\ntype Deps struct {\n\tFrom mail.Address\n}\n",
	} {
		if got, err := wiring.Declare([]byte(source), mailer); !errors.Is(err, wiring.ErrConflict) || got != nil {
			t.Errorf("%s: got %v\n%s", name, err, got)
		}
	}
	for name, source := range map[string]string{"no Deps": "package types\n", "not a struct": "package types\n\ntype Deps int\n"} {
		if _, err := wiring.Declare([]byte(source), mailer); !errors.Is(err, wiring.ErrUnexpectedShape) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, err := wiring.Declare([]byte("nonsense"), mailer); err == nil {
		t.Error("a file that isn't Go was accepted")
	}
}

func TestADependencyIsProvidedOnce(t *testing.T) {
	for name, source := range map[string]string{
		"fresh":              freshServer,
		"empty":              "package main\n\nvar deps = types.Deps{}\n",
		"over several lines": "package main\n\nvar deps = types.Deps{\n\tPinger: ping, // pings\n}\n",
		"inside the package": "package types\n\nvar deps = Deps{Pinger: ping}\n",
	} {
		provided, err := wiring.Provide([]byte(source), "Mailer", "mailtest.New()", "example.com/lib/mailtest")
		check(t, name, string(provided), err, "mailtest.New()", `"example.com/lib/mailtest"`)
		if strings.Count(string(provided), "ping") != strings.Count(source, "ping") || strings.Count(string(provided), "//") != strings.Count(source, "//") {
			t.Errorf("%s lost something:\n%s", name, provided)
		}
		again, err := wiring.Provide(provided, "Mailer", "other()")
		if err != nil || string(again) != string(provided) {
			t.Errorf("%s: a second time: %v\n%s", name, err, again)
		}
	}
	for name, source := range map[string]string{
		"no literal":    "package main\n\nfunc main() { var deps types.Deps; _ = deps }\n",
		"without names": "package main\n\nvar deps = types.Deps{ping}\n",
	} {
		if _, err := wiring.Provide([]byte(source), "Mailer", "newMailer()"); !errors.Is(err, wiring.ErrUnexpectedShape) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestACaseIsAddedOnceAndBeforeTheDefault(t *testing.T) {
	body := "return ses.New(context.Background())"
	added, err := wiring.AddCase([]byte(freshMailer), "newMailer", "ses", body, "context", "example.com/lib/ses")
	check(t, "fresh", string(added), err, body, `"context"`, `"example.com/lib/ses"`, "default:")
	if strings.Index(string(added), body) > strings.Index(string(added), "default:") {
		t.Errorf("the case comes after the default:\n%s", added)
	}
	if again, err := wiring.AddCase(added, "newMailer", "ses", "return nil"); err != nil || string(again) != string(added) {
		t.Errorf("a second time: %v\n%s", err, again)
	}
	if same, err := wiring.AddCase([]byte(freshMailer), "newMailer", "console", "return nil"); err != nil || string(same) != freshMailer {
		t.Errorf("a case with several values: %v\n%s", err, same)
	}
	open := "package main\n\nfunc newMailer() mail.Mailer {\n\tswitch os.Getenv(\"MAILER\") {\n\tcase \"console\":\n\t\treturn console.New(os.Stdout)\n\t}\n\treturn nil\n}\n"
	last, err := wiring.AddCase([]byte(open), "newMailer", "ses", body)
	check(t, "no default", string(last), err, body)
	for name, source := range map[string]string{
		"no function": "package main\n",
		"no switch":   "package main\n\nfunc newMailer() mail.Mailer { return nil }\n",
		"other name":  strings.ReplaceAll(freshMailer, "newMailer", "buildMailer"),
	} {
		if _, err := wiring.AddCase([]byte(source), "newMailer", "ses", body); !errors.Is(err, wiring.ErrUnexpectedShape) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestAProvidedValueCanBeRead(t *testing.T) {
	for source, want := range map[string]string{
		"package main\n\nvar deps = types.Deps{Pinger: ping, Mailer: smtp.New(\"host\")}\n": `smtp.New("host")`,
		"package main\n\nvar deps = types.Deps{Mailer: newMailer()}\n":                      "newMailer()",
		"package main\n\nvar deps = types.Deps{Pinger: ping}\n":                             "",
		"package main\n": "",
		"package main\n\nfunc main() { deps := types.Deps{Pinger: ping}; deps.Mailer = smtp.New(); serve(deps) }\n":               "smtp.New()",
		"package main\n\nfunc main() { var deps types.Deps; var err error; deps.Mailer, err = ses.New(ctx); serve(deps, err) }\n": "ses.New(ctx)",
		"package main\n\nfunc main() { deps.Pinger, deps.Mailer = ping, newMailer() }\n":                                          "newMailer()",
		"package main\n\nfunc main() { server.Mailer = other; serve(types.Deps{Mailer: newMailer()}) }\n":                         "newMailer()",
		"package main\n\nfunc main() { mailer := deps.Mailer; Mailer = mailer }\n":                                                "",
	} {
		if got, err := wiring.Provided([]models.File{{Path: "main.go", Content: []byte(source)}}, "Mailer"); err != nil || got != want {
			t.Errorf("got %q, %v, want %q", got, err, want)
		}
	}
	assigned := models.File{Path: "jobs.go", Content: []byte("package main\n\nfunc start() { worker.Mailer = other }\n")}
	literal := models.File{Path: "main.go", Content: []byte("package main\n\nvar deps = types.Deps{Mailer: newMailer()}\n")}
	for _, files := range [][]models.File{{assigned, literal}, {literal, assigned}} {
		if got, err := wiring.Provided(files, "Mailer"); err != nil || got != "newMailer()" {
			t.Errorf("an assignment in another file: got %q, %v", got, err)
		}
	}
	if _, err := wiring.Provided([]models.File{literal, {Path: "broken.go", Content: []byte("nonsense")}}, "Mailer"); err == nil || !strings.Contains(err.Error(), "broken.go") {
		t.Errorf("a file that isn't Go: got %v", err)
	}
}
