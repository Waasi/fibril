package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

func AddPublicWrites(content []byte, entries []string) ([]byte, error) {
	return ReplacePublicWrites(content, nil, entries)
}

func ReplacePublicWrites(content []byte, removed, added []string) ([]byte, error) {
	found, err := findPublicWrites(content)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ConfigFilename, err)
	}
	listed := []string{}
	for _, entry := range found.listed {
		if !slices.Contains(removed, entry) || slices.Contains(added, entry) {
			listed = append(listed, entry)
		}
	}
	for _, entry := range added {
		if !slices.Contains(listed, entry) {
			listed = append(listed, entry)
		}
	}
	if slices.Equal(listed, found.listed) || len(listed) == 0 && !found.isListed {
		return content, nil
	}
	var list bytes.Buffer
	encoder := json.NewEncoder(&list)
	encoder.SetEscapeHTML(false)
	separator := " "
	if indent := indentOf(content); strings.Contains(indent, "\n") {
		separator = indent
		encoder.SetIndent(strings.TrimPrefix(indent, "\n"), strings.TrimPrefix(indent, "\n"))
	}
	if err := encoder.Encode(listed); err != nil {
		return nil, err
	}
	replacement := strings.TrimSuffix(list.String(), "\n")
	if !found.isListed {
		replacement = "," + separator + `"publicWrites": ` + replacement
	}
	return slices.Concat(content[:found.start], []byte(replacement), content[found.end:]), nil
}

func findPublicWrites(content []byte) (publicWrites, error) {
	var found publicWrites
	decoder := json.NewDecoder(bytes.NewReader(content))
	opening, err := decoder.Token()
	if err != nil {
		return found, err
	}
	if opening != json.Delim('{') {
		return found, errNoObject
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return found, err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return found, err
		}
		end := int(decoder.InputOffset())
		name, _ := key.(string)
		switch {
		case strings.EqualFold(name, "publicWrites"):
			found = publicWrites{start: end - len(value), end: end, isListed: true}
			if err := json.Unmarshal(value, &found.listed); err != nil {
				return found, err
			}
		case !found.isListed:
			found.start, found.end = end, end
		}
	}
	_, err = decoder.Token()
	return found, err
}

func indentOf(content []byte) string {
	_, inside, _ := strings.Cut(string(content), "{")
	space := inside[:len(inside)-len(strings.TrimLeft(inside, " \t\r\n"))]
	if index := strings.LastIndex(space, "\n"); index >= 0 {
		return space[index:]
	}
	return ""
}
