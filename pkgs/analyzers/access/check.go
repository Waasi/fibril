package access

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/waasi/fibril/pkgs/models"
)

func (found *inspector) check(registered registration) {
	name, arguments := registered.method.Sel.Name, registered.call.Args
	methods, isRoute := routeWrites[name]
	route := found.scopeOf(registered.method.X)
	handlers := arguments
	switch {
	case name == "Use":
		paths, handlers := found.usePaths(route, arguments)
		var outer access
		for _, path := range paths {
			outer.isSignedIn = outer.isSignedIn || found.covering(path, registered).isSignedIn
		}
		found.reportUseless(registered, found.declared(handlers), outer)
		return
	case name == "Group":
		found.reportUseless(registered, found.declared(arguments[1:]), found.covering(found.under(route, arguments[0]), registered))
		return
	case !isRoute:
		return
	case name == "Add":
		methods, handlers = found.addedWrites(arguments[0]), arguments[1:]
	}
	if !found.isChain(registered.method.X) {
		route, handlers = found.under(route, handlers[0]), handlers[1:]
	}
	own, outer := found.declared(handlers), found.covering(route, registered)
	switch {
	case own.isSignedIn || outer.isSignedIn:
		found.reportUseless(registered, own, access{isSignedIn: true})
	case !own.isPublic && !outer.isPublic:
		found.pass.Reportf(registered.method.Sel.Pos(), "This route doesn't say who may use it. Before its handler, add router.middlewares.Authentication.RequireUser for signed-in people, or conventions.Public for everyone.")
	case len(methods) > 0:
		found.checkWrites(registered, route, methods)
	}
}

func (found *inspector) covering(route scope, registered registration) access {
	var outer access
	for _, covering := range found.coverage {
		if covering.covers(route, registered) {
			outer.isPublic = outer.isPublic || covering.isPublic
			outer.isSignedIn = outer.isSignedIn || covering.isSignedIn
		}
	}
	return outer
}

func (found *inspector) reportUseless(registered registration, own, outer access) {
	if own.isPublic && (own.isSignedIn || outer.isSignedIn) {
		found.pass.Reportf(registered.method.Sel.Pos(), "conventions.Public has no effect here, because RequireUser already asks for a signed-in user. Remove one of them.")
	}
}

func (found *inspector) checkWrites(registered registration, route scope, methods []string) {
	position := registered.method.Sel.Pos()
	if !route.isKnown {
		if found.hasUsers {
			found.pass.Reportf(position, "This public route changes data, so its path must be listed in publicWrites in %s. Write the path as a constant, on a router that is assigned once.", configFile)
		}
		return
	}
	path := "/" + strings.TrimPrefix(route.path, "/")
	for _, method := range methods {
		entry := method + " " + path
		if !slices.Contains(found.writes, entry) {
			found.writes = append(found.writes, entry)
		}
		switch {
		case !found.hasUsers:
		case found.current.Folder == "cmd":
			found.pass.Reportf(position, "Anyone can change data with %s. Protect it with middlewares.Authentication.RequireUser, or, if it must be public, move the route to routers/ and add %q to publicWrites in %s.", entry, entry, configFile)
		case !slices.Contains(found.listed, entry):
			found.pass.Reportf(position, "Anyone can change data with %s. Protect it with router.middlewares.Authentication.RequireUser, or, if it must be public, add %q to publicWrites in %s.", entry, entry, configFile)
		}
	}
}

func (found *inspector) addedWrites(list ast.Expr) []string {
	literal, ok := ast.Unparen(list).(*ast.CompositeLit)
	if !ok {
		return writes
	}
	var added []string
	for _, element := range literal.Elts {
		method, ok := found.text(element)
		if !ok {
			return writes
		}
		if slices.Contains(writes, strings.ToUpper(method)) {
			added = append(added, strings.ToUpper(method))
		}
	}
	return added
}

func (found *inspector) isChain(receiver ast.Expr) bool {
	name := found.pass.TypesInfo.TypeOf(receiver).String()
	return strings.HasSuffix(name, ".Register") || strings.HasSuffix(name, ".Registering")
}

func readConfig(pass *analysis.Pass) (root string, publicWrites []string, err error) {
	if len(pass.Files) == 0 {
		return "", nil, nil
	}
	folder := filepath.Dir(pass.Fset.PositionFor(pass.Files[0].Package, false).Filename)
	for {
		content, err := os.ReadFile(filepath.Join(folder, configFile))
		if err == nil {
			var config models.Config
			if err := json.Unmarshal(content, &config); err != nil {
				return "", nil, fmt.Errorf("read %s: %w", configFile, err)
			}
			return folder, config.PublicWrites, nil
		}
		parent := filepath.Dir(folder)
		if !errors.Is(err, fs.ErrNotExist) {
			return "", nil, fmt.Errorf("read %s: %w", configFile, err)
		}
		if parent == folder {
			return "", nil, nil
		}
		folder = parent
	}
}
