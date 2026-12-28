package models

import (
	"fmt"
	"strings"
)

func ParseAction(resource Resource, name string) (Action, error) {
	action := Action{name: snake(name), resource: resource}
	if err := checkIdentifier("action", action.name); err != nil {
		return Action{}, err
	}
	if reservedActions[action.name] {
		return Action{}, fmt.Errorf("%w: action %q is reserved, choose another name such as %s_%s", ErrInvalidName, name, name, resource.name)
	}
	words := strings.Split(action.name, "_")
	if last := words[len(words)-1]; len(words) > 1 && buildConstraintSuffixes[last] {
		return Action{}, fmt.Errorf("%w: action %q would create %s.go, which Go only builds for %s", ErrInvalidName, name, action.name, last)
	}
	return action, nil
}

func (action Action) Name() string {
	return action.name
}

func (action Action) Field() string {
	return pascal(action.name)
}

func (action Action) Function() string {
	field := action.Field()
	return strings.ToLower(field[:1]) + field[1:]
}

func (action Action) Filename() string {
	return action.name + ".go"
}

func (action Action) TestFilename() string {
	return action.name + "_test.go"
}

func (action Action) View() string {
	if convention, ok := action.convention(); ok {
		return convention.view
	}
	return action.Field()
}

func (action Action) IsMember() bool {
	convention, ok := action.convention()
	return !ok || convention.member
}

func (action Action) Route() Route {
	collection := "/" + action.resource.Collection()
	convention, ok := action.convention()
	switch {
	case !ok:
		return Route{Method: "POST", Path: collection + "/:id/" + action.name}
	case convention.member:
		return Route{Method: convention.method, Path: collection + "/:id"}
	}
	return Route{Method: convention.method, Path: collection}
}

func (action Action) convention() (conventionalAction, bool) {
	if convention, ok := conventionalActions[action.name]; ok {
		return convention, true
	}
	for _, spelling := range action.resource.spellings() {
		if verb, ok := strings.CutSuffix(action.name, "_"+spelling); ok {
			convention, known := conventionalActions[verb]
			return convention, known
		}
	}
	return conventionalAction{}, false
}
