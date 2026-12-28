package models

import (
	"fmt"
	"strings"
)

func ParseEmail(name string) (Email, error) {
	email := Email{name: snake(name)}
	if err := checkIdentifier("email", email.name); err != nil {
		return Email{}, err
	}
	if email.name == emailLayout || strings.HasSuffix(email.name, compiledSuffix) {
		return Email{}, fmt.Errorf("%w: email %q is reserved, choose another name", ErrInvalidName, name)
	}
	return email, checkBuildConstraint("email", email.name)
}

func (email Email) Name() string {
	return email.name
}

func (email Email) Type() string {
	return pascal(email.name)
}

func (email Email) Function() string {
	return "Send" + email.Type()
}

func (email Email) View() string {
	function := email.Type()
	return strings.ToLower(function[:1]) + function[1:] + "HTML"
}

func (email Email) Paths() []string {
	var paths []string
	for _, suffix := range []string{".go", ".templ", "_templ.go", "_test.go"} {
		paths = append(paths, EmailFolder+"/"+email.name+suffix)
	}
	return paths
}
