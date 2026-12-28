package models

import "testing"

func TestExamplePathsMatchTheirRoute(t *testing.T) {
	for path, want := range map[string]string{
		"/users/:id": "/users/1", "/a/:from-:to": "/a/1-1", "/files/*": "/files/1", "/c/:id?": "/c/1", "/a/:id<int>/b": "/a/1/b", "/h/:name<minLen(3)>": "", "/": "/",
	} {
		route := Route{Method: "GET", Path: path}
		if route.HasExample() != (want != "") || (want != "" && route.Example() != want) {
			t.Errorf("%s: got %s, %t", path, route.Example(), route.HasExample())
		}
	}
}
