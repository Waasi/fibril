package resource

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ast/astutil"
)

func DeclaredNames(filename string, source []byte) []string {
	if path.Ext(filename) == ".go" {
		if file, _ := parser.ParseFile(token.NewFileSet(), "", source, parser.SkipObjectResolution); file != nil {
			return declaredNames(file)
		}
	}
	var names []string
	for _, match := range templDeclaration.FindAllSubmatch(source, -1) {
		names = append(names, string(match[1]))
	}
	return names
}

func WithoutDeclarations(filename string, source []byte, names []string) ([]byte, error) {
	declared := DeclaredNames(filename, source)
	isKnown := func(name string) bool { return slices.Contains(names, name) }
	switch {
	case !slices.ContainsFunc(declared, isKnown):
		return source, nil
	case !slices.ContainsFunc(declared, func(name string) bool { return !isKnown(name) }):
		return nil, nil
	case path.Ext(filename) == ".go":
		return withoutGoDeclarations(source, isKnown)
	}
	return withoutTemplates(source, names), nil
}

func withoutGoDeclarations(source []byte, isKnown func(string) bool) ([]byte, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	before := usedPackages(file)
	file.Decls = slices.DeleteFunc(file.Decls, func(declaration ast.Decl) bool {
		return slices.ContainsFunc(namesOf(declaration), isKnown)
	})
	after := usedPackages(file)
	for _, spec := range slices.Clone(file.Imports) {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		if name := packageName(imported); before[name] && !after[name] {
			astutil.DeleteImport(files, file, imported)
		}
	}
	var result bytes.Buffer
	if err := format.Node(&result, files, file); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}

func withoutTemplates(source []byte, names []string) []byte {
	for _, name := range names {
		block := regexp.MustCompile(`(?ms)^templ ` + regexp.QuoteMeta(name) + `\(.*?^}\n\n?`)
		source = block.ReplaceAll(source, nil)
	}
	return templImport.ReplaceAllFunc(source, func(line []byte) []byte {
		imported := string(templImport.FindSubmatch(line)[1])
		if bytes.Contains(source, []byte(packageName(imported)+".")) {
			return line
		}
		return nil
	})
}

func usedPackages(file *ast.File) map[string]bool {
	used := map[string]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if name, ok := selector.X.(*ast.Ident); ok {
				used[name.Name] = true
			}
		}
		return true
	})
	return used
}

func packageName(imported string) string {
	name := path.Base(imported)
	if _, err := strconv.Atoi(strings.TrimPrefix(name, "v")); err == nil {
		return path.Base(path.Dir(imported))
	}
	return name
}
