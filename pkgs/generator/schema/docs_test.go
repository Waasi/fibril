package schema

import (
	"maps"
	"os"
	"strings"
	"testing"
)

func TestDocsListEveryFieldType(t *testing.T) {
	page, err := os.ReadFile("../../../docs/reference/fields.md")
	if err != nil {
		t.Fatal(err)
	}
	table, _, _ := strings.Cut(string(page), "\n## ")
	for name := range maps.Keys(scalars) {
		if !strings.Contains(table, "`"+name+"`") {
			t.Errorf("add the type %s to the table", name)
		}
	}
	for name := range maps.Keys(referenceNames) {
		if !strings.Contains(table, "`"+name+"`") {
			t.Errorf("add the type %s to the table", name)
		}
	}
}
