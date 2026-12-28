package inflect

import (
	"strings"
	"unicode"
)

func Words(name string) []string {
	var words []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			words = append(words, separate(string(current))...)
			current = nil
		}
	}
	runes := []rune(name)
	for index, char := range runes {
		if char == '_' || char == '-' || char == ' ' {
			flush()
			continue
		}
		if unicode.IsUpper(char) && len(current) > 0 && startsWord(runes, index) {
			flush()
		}
		current = append(current, char)
	}
	flush()
	return words
}

func Canonical(name string) string {
	return Snake(Pascal(name))
}

func Pascal(name string) string {
	var result strings.Builder
	for _, word := range Words(name) {
		result.WriteString(titled(word))
	}
	return result.String()
}

func Camel(name string) string {
	var result strings.Builder
	for index, word := range Words(name) {
		if index > 0 {
			word = capitalized(word)
		}
		result.WriteString(word)
	}
	return result.String()
}

func Snake(name string) string {
	return strings.Join(Words(name), "_")
}

func Joined(name string) string {
	return strings.Join(Words(name), "")
}

func Label(field string) string {
	field, _, _ = strings.Cut(field, "[")
	if base := strings.TrimSuffix(field, "Ids"); base != "" && base != field {
		field = Plural(base)
	} else if base := strings.TrimSuffix(field, "Id"); base != "" {
		field = base
	}
	words := strings.Join(Words(field), " ")
	if words == "" {
		return ""
	}
	return capitalized(words)
}

func Plural(name string) string {
	return changeLast(name, pluralWord)
}

func Singular(name string) string {
	return changeLast(name, singularWord)
}

func changeLast(name string, change func(string) string) string {
	words := Words(name)
	if len(words) == 0 {
		return name
	}
	last := len(words) - 1
	words[last] = change(words[last])
	return strings.Join(words, "_")
}

func pluralWord(word string) string {
	word = singularWord(word)
	if uncountable[word] || initialisms[word] && strings.HasSuffix(word, "s") {
		return word
	}
	if known, ok := irregular[word]; ok {
		return known
	}
	switch {
	case strings.HasSuffix(word, "y") && len(word) > 1 && !strings.ContainsRune("aeiou", rune(word[len(word)-2])):
		return strings.TrimSuffix(word, "y") + "ies"
	case hasAnySuffix(word, "s", "x", "z", "ch", "sh"):
		return word + "es"
	}
	return word + "s"
}

func singularWord(word string) string {
	if uncountable[word] || initialisms[word] || irregular[word] != "" {
		return word
	}
	if base := strings.TrimSuffix(word, "s"); initialisms[base] {
		return base
	}
	if known, ok := singularOfIrregular[word]; ok {
		return known
	}
	switch {
	case strings.HasSuffix(word, "ies") && len(word) > 4:
		return strings.TrimSuffix(word, "ies") + "y"
	case hasAnySuffix(word, "ouses", "auses"):
		return strings.TrimSuffix(word, "s")
	case hasAnySuffix(word, "sses", "shes", "ches", "xes", "zzes", "uses"):
		return strings.TrimSuffix(word, "es")
	case hasAnySuffix(word, "ss", "us", "is"):
		return word
	case len(word) > 1:
		return strings.TrimSuffix(word, "s")
	}
	return word
}

func startsWord(runes []rune, index int) bool {
	if !unicode.IsUpper(runes[index-1]) {
		return true
	}
	nextIsLower := index+1 < len(runes) && unicode.IsLower(runes[index+1])
	return nextIsLower && !endsInPluralInitialism(runes, index)
}

func endsInPluralInitialism(runes []rune, index int) bool {
	return runes[index+1] == 's' && (index+2 == len(runes) || !unicode.IsLower(runes[index+2]))
}

func separate(word string) []string {
	lower := strings.ToLower(word)
	if base := strings.TrimSuffix(word, "s"); base == strings.ToUpper(word[:len(base)]) {
		if parts := asInitialisms(lower[:len(base)]); len(parts) > 0 {
			parts[len(parts)-1] += lower[len(base):]
			return parts
		}
	}
	return []string{lower}
}

func asInitialisms(text string) []string {
	if initialisms[text] {
		return []string{text}
	}
	for end := len(text) - 1; end > 0; end-- {
		if !initialisms[text[:end]] {
			continue
		}
		if rest := asInitialisms(text[end:]); rest != nil {
			return append([]string{text[:end]}, rest...)
		}
	}
	return nil
}

func titled(word string) string {
	singular := strings.TrimSuffix(word, "s")
	switch {
	case initialisms[word]:
		return strings.ToUpper(word)
	case initialisms[singular]:
		return strings.ToUpper(singular) + "s"
	}
	return capitalized(word)
}

func capitalized(word string) string {
	return strings.ToUpper(word[:1]) + word[1:]
}

func hasAnySuffix(word string, suffixes ...string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(word, suffix) {
			return true
		}
	}
	return false
}

func invert(source map[string]string) map[string]string {
	inverted := map[string]string{}
	for key, value := range source {
		inverted[value] = key
	}
	return inverted
}

func Mentions(name, wanted string) bool {
	for {
		_, rest, found := strings.Cut(name, wanted)
		if !found {
			return false
		}
		if next := strings.IndexFunc(rest, unicode.IsLower); next != 0 {
			return true
		}
		name = rest
	}
}
