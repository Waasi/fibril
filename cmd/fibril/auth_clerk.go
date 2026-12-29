package main

import (
	"errors"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
)

func (plan *authPlan) addClerk(found project.Project) error {
	files, err := scaffold.ClerkAuth{Module: found.Module}.Files()
	plan.files = append(plan.files, files...)
	return err
}

func (plan *authPlan) connectClerkPages(root string) error {
	current, err := plan.contentOf(root, pageLayout)
	if err != nil {
		return err
	}
	content := string(current)
	if strings.Contains(content, clerkComponent) {
		return nil
	}
	before, after, hasHead := strings.Cut(content, headEnd)
	indent := before[strings.LastIndex(before, "\n")+1:]
	if !hasHead || strings.TrimSpace(indent) != "" || strings.Contains(after, headEnd) {
		plan.manual = append(plan.manual, "In your page layout in views/components, add this inside <head>, so that Clerk loads on your pages:\n  "+clerkComponent)
		return nil
	}
	plan.replace(models.File{Path: pageLayout, Content: []byte(before + "\t" + clerkComponent + "\n" + indent + headEnd + after), Update: true})
	return nil
}

func (plan *authPlan) contentOf(root, name string) ([]byte, error) {
	for _, planned := range plan.files {
		if planned.Path == name {
			return planned.Content, nil
		}
	}
	return readProjectFile(root, name)
}

func checkClerkUser(fields []wiring.Field) error {
	isClerkID := func(field wiring.Field) bool { return isStoredAs(field, "ClerkID", "clerkId") }
	isEmail := func(field wiring.Field) bool { return isStoredAs(field, "Email", "email") && allowsEmpty(field) }
	if slices.ContainsFunc(fields, isClerkID) && slices.ContainsFunc(fields, isEmail) {
		return nil
	}
	return errors.New("users of Clerk have an ID, and an email only once it's verified. Give the User model in pkgs/models/users these fields, then run the command again:\n  Email string `json:\"email\" bson:\"email\" validate:\"omitempty,email\"`\n  ClerkID string `json:\"clerkId\" bson:\"clerkId\" validate:\"required\"`")
}

func allowsEmpty(field wiring.Field) bool {
	rules := field.Tag.Get("validate")
	return rules == "" || (slices.Contains(strings.Split(rules, ","), "omitempty") && !isRequired(field))
}
