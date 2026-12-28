package models

import (
	"fmt"
	"go/token"
	"go/types"
	"strings"
	"unicode"
)

func snake(name string) string {
	runes := []rune(name)
	var result strings.Builder
	for index, char := range runes {
		switch {
		case char == '-':
			result.WriteRune('_')
		case unicode.IsUpper(char):
			if index > 0 && startsWord(runes, index) {
				result.WriteRune('_')
			}
			result.WriteRune(unicode.ToLower(char))
		default:
			result.WriteRune(char)
		}
	}
	return result.String()
}

func startsWord(runes []rune, index int) bool {
	previous := runes[index-1]
	if previous == '_' || previous == '-' {
		return false
	}
	nextIsLower := index+1 < len(runes) && unicode.IsLower(runes[index+1])
	return !unicode.IsUpper(previous) || nextIsLower
}

func pascal(name string) string {
	var result strings.Builder
	for word := range strings.SplitSeq(name, "_") {
		result.WriteString(strings.ToUpper(word[:1]) + word[1:])
	}
	return result.String()
}

func simplePlural(name string) string {
	switch {
	case hasAnySuffix(name, "ss", "us", "x", "ch", "sh"):
		return name + "es"
	case strings.HasSuffix(name, "s"):
		return name
	case strings.HasSuffix(name, "y") && !hasAnySuffix(name, "ay", "ey", "iy", "oy", "uy"):
		return strings.TrimSuffix(name, "y") + "ies"
	}
	return name + "s"
}

func hasAnySuffix(name string, suffixes ...string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

func checkIdentifier(kind, name string) error {
	if !snakeName.MatchString(name) {
		return fmt.Errorf("%w: %s %q must be letters, digits and underscores, starting with a letter", ErrInvalidName, kind, name)
	}
	if token.IsKeyword(name) {
		return fmt.Errorf("%w: %s %q is a Go keyword", ErrInvalidName, kind, name)
	}
	return nil
}

func checkBuildConstraint(kind, name string) error {
	words := strings.Split(name, "_")
	if last := words[len(words)-1]; len(words) > 1 && buildConstraintSuffixes[last] {
		return fmt.Errorf("%w: %s %q would create %s.go, which Go only builds for %s", ErrInvalidName, kind, name, name, last)
	}
	return nil
}

func isPredeclared(name string) bool {
	return types.Universe.Lookup(name) != nil
}
