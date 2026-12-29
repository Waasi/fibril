package main

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/resource"
	"github.com/waasi/fibril/pkgs/generator/roots"
	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
)

type goneNames struct {
	module       string
	declarations map[string]map[string]bool
	fields       map[string]map[string]bool
}

func (plan *authPlan) checkUses(found project.Project) error {
	remaining, err := plan.remainingFiles(found.Root)
	if err != nil {
		return err
	}
	gone, err := plan.goneNames(found.Module, remaining)
	if err != nil {
		return err
	}
	var uses []string
	for _, file := range remaining {
		if path.Ext(file.Path) != ".go" || strings.HasSuffix(file.Path, "_templ.go") || slices.Contains(roots.Paths("handlers", "middlewares", "routers"), file.Path) {
			continue
		}
		for _, name := range gone.usedIn(file) {
			uses = append(uses, file.Path+" uses "+name)
		}
		if plan.isInGoneMiddleware(file.Path) {
			uses = append(uses, file.Path+" is in a middleware that goes away")
		}
	}
	if len(uses) == 0 {
		return nil
	}
	return errors.New("signing in with " + plan.provider + " doesn't have these, so nothing was written. Change them, then run the command again:\n  " + strings.Join(uses, "\n  "))
}

func (plan *authPlan) isInGoneMiddleware(name string) bool {
	folder := path.Dir(name)
	isInFolder := func(file models.File) bool { return path.Dir(file.Path) == folder }
	return path.Dir(folder) == "middlewares" && slices.ContainsFunc(plan.change.old, isInFolder) && !slices.ContainsFunc(plan.change.wanted, isInFolder)
}

func (plan *authPlan) remainingFiles(root string) ([]models.File, error) {
	var remaining []models.File
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if slices.Contains([]string{".git", "node_modules", "vendor", "evidence"}, entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > largestSource || slices.Contains(plan.change.removed, relative) {
			return nil
		}
		content := contentIn(plan.files, relative)
		if content == nil {
			if content, err = os.ReadFile(name); err != nil {
				return err
			}
		}
		remaining = append(remaining, models.File{Path: relative, Content: content})
		return nil
	})
	return remaining, err
}

func (plan *authPlan) goneNames(module string, remaining []models.File) (goneNames, error) {
	gone := goneNames{module: module, declarations: map[string]map[string]bool{}, fields: map[string]map[string]bool{}}
	for _, file := range plan.change.old {
		folder := path.Dir(file.Path)
		if strings.HasSuffix(file.Path, "_test.go") || file.Path == accountFile {
			continue
		}
		if gone.declarations[folder] == nil {
			gone.declarations[folder] = map[string]bool{}
		}
		for _, name := range resource.DeclaredNames(file.Path, file.Content) {
			gone.declarations[folder][name] = true
		}
	}
	for _, file := range slices.Concat(remaining, plan.change.wanted) {
		if strings.HasSuffix(file.Path, "_templ.go") || strings.HasSuffix(file.Path, "_test.go") {
			continue
		}
		for _, name := range resource.DeclaredNames(file.Path, file.Content) {
			delete(gone.declarations[path.Dir(file.Path)], name)
		}
	}
	for owner, structure := range map[string]struct{ file, name string }{
		authDependency.Name: {signInTypesFile, authDependency.Type},
		"Authentication":    {signInHandlerFile, "AuthenticationHandler"},
	} {
		fields, err := goneFields(contentIn(plan.change.old, structure.file), contentIn(plan.change.wanted, structure.file), structure.name)
		if err != nil {
			return goneNames{}, err
		}
		gone.fields[owner] = fields
	}
	if plan.isInGoneMiddleware("middlewares/ratelimit/new.go") {
		gone.fields["middlewares"] = map[string]bool{"RateLimit": true}
		gone.fields["shared"] = gone.fields["middlewares"]
	}
	return gone, nil
}

func goneFields(old, wanted []byte, structure string) (map[string]bool, error) {
	before, err := wiring.Fields(old, structure)
	if err != nil {
		return nil, err
	}
	after, err := wiring.Fields(wanted, structure)
	if err != nil {
		return nil, err
	}
	gone := map[string]bool{}
	for _, field := range before {
		gone[field.Name] = true
	}
	for _, field := range after {
		delete(gone, field.Name)
	}
	return gone, nil
}

func (gone goneNames) usedIn(file models.File) []string {
	parsed, _ := parser.ParseFile(token.NewFileSet(), "", file.Content, 0)
	if parsed == nil {
		return nil
	}
	used := map[string]bool{}
	folder, isUnresolved := path.Dir(file.Path), map[*ast.Ident]bool{}
	for _, name := range parsed.Unresolved {
		isUnresolved[name] = true
		if gone.declarations[folder][name.Name] && !strings.HasSuffix(parsed.Name.Name, "_test") {
			used[name.Name] = true
		}
	}
	imported := gone.importedBy(parsed)
	ast.Inspect(parsed, func(node ast.Node) bool {
		selector, isSelector := node.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		name := selector.Sel.Name
		switch owner := selector.X.(type) {
		case *ast.Ident:
			if folder := imported[owner.Name]; isUnresolved[owner] && gone.declarations[folder][name] {
				used[path.Base(folder)+"."+name] = true
			}
			if gone.fields[owner.Name][name] {
				used[owner.Name+"."+name] = true
			}
		case *ast.SelectorExpr:
			if gone.fields[owner.Sel.Name][name] {
				used[owner.Sel.Name+"."+name] = true
			}
		}
		return true
	})
	return slices.Sorted(maps.Keys(used))
}

func (gone goneNames) importedBy(file *ast.File) map[string]string {
	folders := map[string]string{}
	for _, spec := range file.Imports {
		location, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		folder, isOwn := strings.CutPrefix(location, gone.module+"/")
		if !isOwn {
			continue
		}
		name := path.Base(folder)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		folders[name] = folder
	}
	return folders
}

func mentions(files []models.File, setting string) bool {
	name := regexp.MustCompile(`\b` + regexp.QuoteMeta(setting) + `\b`)
	return slices.ContainsFunc(files, func(file models.File) bool {
		isSettings := strings.HasPrefix(path.Base(file.Path), localSettings)
		return !isSettings && path.Ext(file.Path) != ".md" && !bytes.ContainsRune(file.Content, 0) && name.Match(file.Content)
	})
}

func declaredBesides(root, folder string, isIgnored func(name string) bool) ([]string, error) {
	sources, err := readPackage(root, folder)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, source := range sources {
		if !isIgnored(source.Path) {
			names = append(names, resource.DeclaredNames(source.Path, source.Content)...)
		}
	}
	return names, nil
}
