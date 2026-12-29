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
