package conventionstest

import (
	"iter"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func (response Response) nodes() iter.Seq[*html.Node] {
	return func(yield func(*html.Node) bool) {
		document, err := html.Parse(strings.NewReader(response.Body))
		if err != nil {
			response.t.Fatalf("%v: %s", err, response.Body)
		}
		visit(document, yield)
	}
}

func visit(node *html.Node, yield func(*html.Node) bool) bool {
	if node.Type == html.ElementNode && hiddenElements[node.DataAtom] {
		return true
	}
	if !yield(node) {
		return false
	}
	for child := range node.ChildNodes() {
		if !visit(child, yield) {
			return false
		}
	}
	return true
}

func hasAttribute(node *html.Node, name string) bool {
	for _, candidate := range node.Attr {
		if candidate.Key == name {
			return true
		}
	}
	return false
}

func attribute(node *html.Node, name string) string {
	for _, candidate := range node.Attr {
		if candidate.Key == name {
			return candidate.Val
		}
	}
	return ""
}

func textOf(node *html.Node) string {
	var text strings.Builder
	for descendant := range node.Descendants() {
		if descendant.Type == html.TextNode {
			text.WriteString(descendant.Data)
		}
	}
	return text.String()
}

func valuesOf(control *html.Node) []string {
	if isDisabled(control) {
		return nil
	}
	switch control.DataAtom {
	case atom.Input:
		return inputValues(control)
	case atom.Textarea:
		return []string{normalized(textOf(control))}
	case atom.Select:
		return selectedIn(control)
	}
	return nil
}

func inputValues(input *html.Node) []string {
	switch strings.ToLower(attribute(input, "type")) {
	case "submit", "button", "reset", "image":
		return nil
	case "checkbox", "radio":
		if !hasAttribute(input, "checked") {
			return nil
		}
		if !hasAttribute(input, "value") {
			return []string{"on"}
		}
	}
	return []string{attribute(input, "value")}
}

func selectedIn(list *html.Node) []string {
	var enabled, chosen []*html.Node
	for option := range list.Descendants() {
		if option.DataAtom != atom.Option {
			continue
		}
		if hasAttribute(option, "selected") {
			chosen = append(chosen, option)
		}
		if !isDisabled(option) {
			enabled = append(enabled, option)
		}
	}
	if !hasAttribute(list, "multiple") {
		if len(chosen) == 0 && isDropdown(list) {
			chosen = enabled[:min(1, len(enabled))]
		}
		chosen = chosen[max(0, len(chosen)-1):]
	}
	var values []string
	for _, option := range chosen {
		if !isDisabled(option) {
			values = append(values, optionValue(option))
		}
	}
	return values
}

func isDropdown(list *html.Node) bool {
	rows, err := strconv.Atoi(attribute(list, "size"))
	return err != nil || rows <= 1
}

func optionValue(option *html.Node) string {
	if hasAttribute(option, "value") {
		return attribute(option, "value")
	}
	return strings.Join(strings.Fields(textOf(option)), " ")
}

func isDisabled(node *html.Node) bool {
	if hasAttribute(node, "disabled") {
		return true
	}
	for ancestor := range node.Ancestors() {
		isGroup := ancestor.DataAtom == atom.Fieldset || ancestor.DataAtom == atom.Optgroup
		if isGroup && hasAttribute(ancestor, "disabled") {
			return true
		}
	}
	return false
}

func normalized(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}
