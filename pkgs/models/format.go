package models

import (
	"fmt"
	"slices"
	"strings"
)

func ParseFormats(names []string) ([]Format, error) {
	requested := map[Format]bool{}
	for _, name := range names {
		format := Format(strings.ToLower(strings.TrimSpace(name)))
		if !slices.Contains(allFormats, format) {
			return nil, fmt.Errorf("%w: %q, choose from html, json and xml", ErrUnknownFormat, name)
		}
		requested[format] = true
	}
	if len(requested) == 0 {
		return nil, fmt.Errorf("%w: name at least one of html, json and xml", ErrUnknownFormat)
	}
	var formats []Format
	for _, format := range allFormats {
		if requested[format] {
			formats = append(formats, format)
		}
	}
	return formats, nil
}

func (format Format) Suffix() string {
	return strings.ToUpper(string(format))
}

func (format Format) ViewFilename() string {
	if format == HTML {
		return "html.templ"
	}
	return string(format) + ".go"
}
