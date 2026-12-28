package conventionstest

import (
	"iter"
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

func selectedIn(node *html.Node) string {
	for option := range node.Descendants() {
		if option.DataAtom == atom.Option && hasAttribute(option, "selected") {
			return attribute(option, "value")
		}
	}
	return ""
}

func normalized(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}
