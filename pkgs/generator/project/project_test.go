package project

import (
	"errors"
	"strings"
	"testing"
)

func TestEmailsNeedAFibrilThatCanSendThem(t *testing.T) {
	for version, isOld := range map[string]bool{"v0.4.0": true, "v0.5.0": false, "v0.4.1-0.20270101000000-abcdefabcdef": true, "v0.5.1": false, "": false} {
		if err := (Project{FibrilVersion: version}).CheckMailVersion("v0.5.0"); errors.Is(err, ErrOldFibril) != isOld {
			t.Errorf("%s: got %v", version, err)
		}
	}
}

func TestRoutesNeedAFibrilThatCanDeclareTheirAccess(t *testing.T) {
	for version, isOld := range map[string]bool{"v0.4.0": true, "v0.5.0": false, "": false} {
		if err := (Project{FibrilVersion: version}).CheckAccessVersion("v0.5.0"); errors.Is(err, ErrOldFibril) != isOld {
			t.Errorf("%s: got %v", version, err)
		}
	}
}

func TestPasswordSignInNeedsAVersionWithAlgorithms(t *testing.T) {
	for version, isOld := range map[string]bool{"v0.5.0": true, "v0.6.0": false, "": false} {
		if err := (Project{FibrilVersion: version}).CheckPasswordVersion("v0.6.0"); errors.Is(err, ErrOldFibril) != isOld {
			t.Errorf("%q: got %v", version, err)
		}
	}
}

func TestOldProjectsAreToldToUpdateFibril(t *testing.T) {
	for _, test := range []struct {
		name, project, current string
		isOld                  bool
	}{
		{"an older project", "v0.3.0", "v0.4.1", true},
		{"a project with the oldest supported version", "v0.4.0", "v0.4.1", false},
		{"a project as old as the command", "v0.3.0", "v0.3.0", false},
		{"a project with local changes to fibril", "", "v0.4.1", false},
		{"a command built from source", "v0.3.0", "(devel)", false},
	} {
		err := Project{FibrilVersion: test.project}.CheckVersion(test.current)
		if errors.Is(err, ErrOldFibril) != test.isOld {
			t.Errorf("%s: got %v", test.name, err)
		}
		if test.isOld && !strings.Contains(err.Error(), "go get github.com/waasi/fibril@v0.4.1 && go mod tidy") {
			t.Errorf("%s: no way to fix it in %v", test.name, err)
		}
	}
}

func TestPublicWritesAreReplacedWithoutChangingTheRest(t *testing.T) {
	for content, want := range map[string]string{
		`{"formats": ["json"], "publicWrites": ["POST /a", "POST /mine"]}`: `{"formats": ["json"], "publicWrites": ["POST /mine","POST /b"]}`,
		`{"publicWrites": ["POST /b", "POST /a"], "db": "mongo"}`:          `{"publicWrites": ["POST /b"], "db": "mongo"}`,
		`{"formats": ["json"]}`: `{"formats": ["json"], "publicWrites": ["POST /b"]}`,
	} {
		if got, err := ReplacePublicWrites([]byte(content), []string{"POST /a", "POST /b"}, []string{"POST /b"}); err != nil || string(got) != want {
			t.Errorf("%s became %s, %v", content, got, err)
		}
	}
	for _, content := range []string{`{"formats": ["json"]}`, `{"publicWrites": ["POST /mine"]}`} {
		if got, err := ReplacePublicWrites([]byte(content), []string{"POST /a"}, nil); err != nil || string(got) != content {
			t.Errorf("%s became %s, %v", content, got, err)
		}
	}
	if got, err := ReplacePublicWrites([]byte(`{"publicWrites": ["POST /a"]}`), []string{"POST /a"}, nil); err != nil || string(got) != `{"publicWrites": []}` {
		t.Errorf("got %s, %v", got, err)
	}
}

func TestPublicWritesAreAddedWithoutChangingTheRest(t *testing.T) {
	entries := []string{"POST /sign-in", "POST /sign-up"}
	for name, test := range map[string]struct{ before, after string }{
		"a new list":        {"{\n  \"formats\": [\n    \"html\"\n  ],\n  \"db\": \"mongo\"\n}\n", "{\n  \"formats\": [\n    \"html\"\n  ],\n  \"db\": \"mongo\",\n  \"publicWrites\": [\n    \"POST /sign-in\",\n    \"POST /sign-up\"\n  ]\n}\n"},
		"other settings":    {"{\n\t\"mine\": {\"publicWrites\": [1]},\n\t\"formats\": [\"html\"]\n}", "{\n\t\"mine\": {\"publicWrites\": [1]},\n\t\"formats\": [\"html\"],\n\t\"publicWrites\": [\n\t\t\"POST /sign-in\",\n\t\t\"POST /sign-up\"\n\t]\n}"},
		"one line":          {`{"formats": ["html"]}`, `{"formats": ["html"], "publicWrites": ["POST /sign-in","POST /sign-up"]}`},
		"entries of people": {"{\n  \"publicWrites\": [\"POST /hooks?a&b\", \"POST /sign-up\"],\n  \"db\": \"mongo\"\n}\n", "{\n  \"publicWrites\": [\n    \"POST /hooks?a&b\",\n    \"POST /sign-up\",\n    \"POST /sign-in\"\n  ],\n  \"db\": \"mongo\"\n}\n"},
		"nothing listed":    {`{"publicWrites": null}`, `{"publicWrites": ["POST /sign-in","POST /sign-up"]}`},
		"everything listed": {`{"publicWrites": [ "POST /sign-up","POST /sign-in" ]}`, `{"publicWrites": [ "POST /sign-up","POST /sign-in" ]}`},
	} {
		updated, err := AddPublicWrites([]byte(test.before), entries)
		if err != nil || string(updated) != test.after {
			t.Errorf("%s: %v\n%s", name, err, updated)
		}
	}
	for _, broken := range []string{"", "[]", "{", `{"publicWrites": "POST /a"}`} {
		if _, err := AddPublicWrites([]byte(broken), entries); err == nil {
			t.Errorf("%q was accepted", broken)
		}
	}
}
