package models

import (
	"fmt"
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

func (route Route) Line(resource Resource, action Action) string {
	return fmt.Sprintf("app.%s(%q, router.handlers.%s.%s)", route.verb(), route.Path, resource.Type(), action.Field())
}

func (route Route) verb() string {
	return route.Method[:1] + strings.ToLower(route.Method[1:])
}
