package models

import (
	"fmt"
	"slices"
	"strings"
)

func ParseRoute(text string) (Route, error) {
	parts := routeShape.FindStringSubmatch(text)
	if parts == nil || strings.ContainsAny(text, "\"`\\") {
		return Route{}, fmt.Errorf("%w: %q must look like \"GET /users/:id\"", ErrInvalidRoute, text)
	}
	return Route{Method: parts[1], Path: parts[2]}, nil
}

func (route Route) HasID() bool {
	return strings.Contains(route.Path+"/", "/:id/")
}

func (route Route) Example() string {
	return routeParameter.ReplaceAllString(route.Path, "1")
}

func (route Route) HasExample() bool {
	for _, parameter := range routeParameter.FindAllStringSubmatch(route.Path, -1) {
		switch parameter[2] {
		case "", "int", "float", "bool":
		default:
			return false
		}
	}
	return true
}

func (route Route) IsUnder(prefix string) bool {
	prefix = strings.TrimSuffix(prefix, "/")
	return route.Path == prefix || strings.HasPrefix(route.Path, prefix+"/")
}

func (route Route) Line(resource Resource, action Action, middlewares ...string) string {
	handler := fmt.Sprintf("router.handlers.%s.%s", resource.Type(), action.Field())
	return fmt.Sprintf("app.%s(%q, %s)", route.verb(), route.Path, strings.Join(append(slices.Clone(middlewares), handler), ", "))
}

func (route Route) verb() string {
	return route.Method[:1] + strings.ToLower(route.Method[1:])
}
