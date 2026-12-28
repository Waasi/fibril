package conventionstest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func (response Response) String() string {
	body := response.Body
	if response.isHTML() {
		body = response.Text()
	}
	if len(body) > shownBytes {
		body = body[:shownBytes] + "..."
	}
	return fmt.Sprintf("%s [%s]: %d %s\n%s", response.name, response.accept, response.Status, response.Header.Get("Content-Type"), body)
}

func (response Response) Expect(status int) Response {
	response.t.Helper()
	contentType := response.Header.Get("Content-Type")
	switch {
	case response.Status != status:
		response.t.Errorf("want status %d: %s", status, response)
	case status == http.StatusOK && !strings.HasPrefix(contentType, response.accept):
		response.t.Errorf("want %s: %s", response.accept, response)
	}
	return response
}

func (response Response) Shows(texts ...string) Response {
	response.t.Helper()
	shown := response.Text()
	for _, text := range texts {
		if !strings.Contains(shown, text) {
			response.t.Errorf("%q is missing: %s", text, response)
		}
	}
	return response
}

func (response Response) Hides(texts ...string) Response {
	response.t.Helper()
	shown := response.Text()
	for _, text := range texts {
		if strings.Contains(shown, text) {
			response.t.Errorf("%q is shown: %s", text, response)
		}
	}
	return response
}

func (response Response) Keeps(form url.Values) Response {
	response.t.Helper()
	kept := response.Form()
	for name, values := range form {
		for _, value := range values {
			if value != "" && !slices.Contains(kept[name], normalized(value)) {
				response.t.Errorf("%s has %q, want %q: %s", name, kept[name], value, response)
			}
		}
	}
	return response
}

func (response Response) Decode(target any) Response {
	response.t.Helper()
	if err := json.Unmarshal([]byte(response.Body), target); err != nil {
		response.t.Fatalf("%v: %s", err, response)
	}
	return response
}

func (response Response) Text() string {
	if !response.isHTML() {
		return response.Body
	}
	var words []string
	for node := range response.nodes() {
		if node.Type == html.TextNode {
			words = append(words, strings.Fields(node.Data)...)
		}
	}
	return strings.Join(words, " ")
}

func (response Response) Form() url.Values {
	response.t.Helper()
	form := url.Values{}
	for node := range response.nodes() {
		name := attribute(node, "name")
		if name == "" {
			continue
		}
		switch node.DataAtom {
		case atom.Input:
			kind := attribute(node, "type")
			if isChoice := kind == "checkbox" || kind == "radio"; !isChoice || hasAttribute(node, "checked") {
				form.Add(name, attribute(node, "value"))
			}
		case atom.Textarea:
			form.Add(name, normalized(textOf(node)))
		case atom.Select:
			form.Add(name, selectedIn(node))
		}
	}
	return form
}

func (response Response) isHTML() bool {
	return strings.HasPrefix(response.Header.Get("Content-Type"), HTML)
}
