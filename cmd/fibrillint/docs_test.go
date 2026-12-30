package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestDocsExplainEveryRule(t *testing.T) {
	content, err := os.ReadFile("../../docs/reference/fibrillint.md")
	if err != nil {
		t.Fatal(err)
	}
	page := string(content)
	var names []string
	for _, rule := range rules {
		names = append(names, rule.Name)
		_, section, isThere := strings.Cut(page, "\n## "+rule.Name+"\n")
		section, _, _ = strings.Cut(section, "\n## ")
		folder := "@/snippets/rules/" + rule.Name + "/"
		if !isThere || !strings.Contains(section, folder+"wrong/") || !strings.Contains(section, folder+"message.txt") {
			t.Errorf("add a section ## %s with its wrong example and its message", rule.Name)
		}
		if strings.Count(section, "<<< @/snippets/") < 3 {
			t.Errorf("show how to fix the example of %s", rule.Name)
		}
	}
	for _, title := range regexp.MustCompile(`(?m)^## ([a-z]+)$`).FindAllStringSubmatch(page, -1) {
		if !slices.Contains(names, title[1]) {
			t.Errorf("%s is not a rule", title[1])
		}
	}
	folders, err := filepath.Glob("../../docs/snippets/rules/*")
	if err != nil || len(folders) != len(rules) {
		t.Errorf("%d rules have an example, want %d (%v)", len(folders), len(rules), err)
	}
}
