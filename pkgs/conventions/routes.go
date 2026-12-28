package conventions

import (
	"encoding/json"
	"os"
	"reflect"
	"runtime"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/models"
)

func Routes(app *fiber.App) []models.RouteInfo {
	endpoints := app.GetRoutes(true)
	infos := make([]models.RouteInfo, 0, len(endpoints))
	var prefixes []fiber.Route
	for _, route := range app.GetRoutes() {
		if len(endpoints) == 0 || !isSameRoute(route, endpoints[0]) {
			prefixes = append(prefixes, route)
			continue
		}
		endpoints = endpoints[1:]
		infos = append(infos, describeRoute(route, prefixes))
	}
	return infos
}

func writeRoutes(app *fiber.App, path string) error {
	content, err := json.Marshal(Routes(app))
	if err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o600)
}

func isSameRoute(left, right fiber.Route) bool {
	return left.Method == right.Method && left.Path == right.Path &&
		len(left.Handlers) == len(right.Handlers) &&
		(len(left.Handlers) == 0 || pointer(left.Handlers[0]) == pointer(right.Handlers[0]))
}

func describeRoute(route fiber.Route, prefixes []fiber.Route) models.RouteInfo {
	info := models.RouteInfo{Method: route.Method, Path: route.Path, Middlewares: []string{}}
	for _, prefix := range prefixes {
		if prefix.Method == route.Method && covers(prefix.Path, route.Path) {
			info.Middlewares = append(info.Middlewares, handlerNames(prefix.Handlers)...)
		}
	}
	names := handlerNames(route.Handlers)
	if len(names) > 0 {
		last := len(names) - 1
		info.Handler = names[last]
		info.Middlewares = append(info.Middlewares, names[:last]...)
	}
	return info
}

func covers(prefix, path string) bool {
	prefix = strings.TrimSuffix(prefix, "/")
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func handlerNames(handlers []fiber.Handler) []string {
	names := make([]string, 0, len(handlers))
	for _, handler := range handlers {
		names = append(names, handlerName(runtime.FuncForPC(pointer(handler)).Name()))
	}
	return names
}

func pointer(handler fiber.Handler) uintptr {
	return reflect.ValueOf(handler).Pointer()
}

func handlerName(symbol string) string {
	symbol = strings.ReplaceAll(symbol, "[...]", "")
	parts := strings.Split(symbol[strings.LastIndex(symbol, "/")+1:], ".")
	last := len(parts) - 1
	for last > 1 && closureName.MatchString(parts[last]) {
		last--
	}
	name := strings.TrimSuffix(parts[last], "-fm")
	return parts[0] + "." + strings.ToUpper(name[:1]) + name[1:]
}
