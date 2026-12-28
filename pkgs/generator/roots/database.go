package roots

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/utils/inflect"
	"github.com/waasi/fibril/pkgs/utils/testfiles"
)

func Migrations(root string) ([]models.Migration, error) {
	entries, err := os.ReadDir(filepath.Join(root, "pkgs", "db", "migrations"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var found []models.Migration
	for _, entry := range entries {
		if migration, ok := models.ReadMigration(entry.Name()); ok && !entry.IsDir() {
			found = append(found, migration)
		}
	}
	return found, nil
}

func databaseFiles(root, module string) ([]models.File, error) {
	migrations, err := Migrations(root)
	if err != nil {
		return nil, err
	}
	found, err := Models(root)
	if err != nil {
		return nil, err
	}
	values := databaseValues{Module: module, Models: found, Migrations: migrations}
	files, err := renderGenerated("templates/database", "", values)
	if err != nil {
		return nil, err
	}
	finders, err := finderTests(root, found)
	return append(files, finders...), err
}

func finderTests(root string, found []Model) ([]models.File, error) {
	folder := filepath.Join(root, "pkgs", "mongo")
	subtree, err := fs.Sub(templates, "templates/finder")
	if err != nil {
		return nil, err
	}
	var files []models.File
	for _, model := range found {
		if _, err := os.Stat(filepath.Join(folder, model.Package+"_test.go")); err != nil {
			continue
		}
		for _, finder := range model.Finders {
			hasTest, err := hasFinderTest(folder, model, finder)
			if err != nil {
				return nil, err
			}
			if hasTest {
				continue
			}
			rendered, err := engine.Render(subtree, finderValues{Model: model, Finder: finder})
			if err != nil {
				return nil, err
			}
			rendered[0].Path = path.Join("pkgs", "mongo", rendered[0].Path)
			files = append(files, rendered...)
		}
	}
	return files, nil
}

func (values finderValues) Filename() string {
	return values.Package + "_" + inflect.Snake(values.Finder) + "_test.go"
}

func hasFinderTest(folder string, model Model, finder string) (bool, error) {
	own, err := testfiles.Tests(filepath.Join(folder, model.Package+"_test.go"), filepath.Join(folder, model.Package+"_*_test.go"))
	if err != nil {
		return false, err
	}
	all, err := testfiles.Tests(filepath.Join(folder, "*_test.go"))
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(own, func(name string) bool { return inflect.Mentions(name, finder) }) ||
		slices.ContainsFunc(all, func(name string) bool {
			return inflect.Mentions(name, finder) && inflect.Mentions(name, model.Type)
		}), nil
}

func (values databaseValues) UsesStore() bool {
	for _, model := range values.Models {
		if !model.HasInterface {
			return true
		}
	}
	return false
}

func (model Model) Interface() string {
	if model.HasInterface {
		return model.Package + "." + storeInterface
	}
	return "data.Store[" + model.Package + "." + model.Type + "]"
}

func (model Model) FakeStore() string {
	return inflect.Camel(model.Type) + "Store"
}

func (model Model) Plural() string {
	return inflect.Pascal(inflect.Plural(model.Type))
}

func Models(root string) ([]Model, error) {
	entries, err := os.ReadDir(filepath.Join(root, "pkgs", "models"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	stores, err := declaredTypes(filepath.Join(root, "pkgs", "mongo"))
	if err != nil {
		return nil, err
	}
	var found []Model
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		declared, err := declaredTypes(filepath.Join(root, "pkgs", "models", entry.Name()))
		if err != nil {
			return nil, err
		}
		for name, declaration := range declared {
			if !declaration.embedsRecord() || inflect.Joined(inflect.Plural(name)) != entry.Name() {
				continue
			}
			if _, ok := stores[name+storeInterface]; !ok {
				return nil, fmt.Errorf("%w: pkgs/models/%s declares %s, but pkgs/mongo has no %sStore: run fibril g model %s", ErrMissingStore, entry.Name(), name, name, name)
			}
			custom, isInterface := declared[storeInterface].spec().(*ast.InterfaceType)
			label, key := declaration.label()
			found = append(found, Model{Package: entry.Name(), Type: name, Label: label, LabelKey: key, HasInterface: isInterface, Finders: methodsOf(custom)})
		}
	}
	return found, nil
}

func methodsOf(custom *ast.InterfaceType) []string {
	if custom == nil {
		return nil
	}
	var names []string
	for _, method := range custom.Methods.List {
		for _, name := range method.Names {
			names = append(names, name.Name)
		}
	}
	return names
}

func ParseModel(folder, name string, content []byte) (Model, error) {
	file, err := parser.ParseFile(token.NewFileSet(), name+".go", content, parser.SkipObjectResolution)
	if err != nil {
		return Model{}, err
	}
	declared, ok := typesIn(file)[name]
	if !ok || !declared.embedsRecord() {
		return Model{}, fmt.Errorf("%s declares no model called %s", folder, name)
	}
	label, key := declared.label()
	return Model{Package: folder, Type: name, Label: label, LabelKey: key}, nil
}

func ModelUsers(root, module, model string, removed []string) ([]string, error) {
	var users []string
	base := os.DirFS(root)
	wanted := []byte(strconv.Quote(module + "/pkgs/models/" + model))
	err := fs.WalkDir(base, ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case slices.Contains(removed, name) || slices.Contains(generatedLists, name) || name != "." && strings.HasPrefix(entry.Name(), "."):
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		case entry.IsDir() || strings.HasSuffix(name, "_templ.go") || path.Ext(name) != ".go" && path.Ext(name) != ".templ":
			return nil
		}
		content, err := fs.ReadFile(base, name)
		if err == nil && bytes.Contains(content, wanted) {
			users = append(users, name)
		}
		return err
	})
	return users, err
}

func declaredTypes(folder string) (map[string]declaration, error) {
	paths, err := filepath.Glob(filepath.Join(folder, "*.go"))
	if err != nil {
		return nil, err
	}
	found := map[string]declaration{}
	for _, name := range paths {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		maps.Copy(found, typesIn(file))
	}
	return found, nil
}

func typesIn(file *ast.File) map[string]declaration {
	found := map[string]declaration{}
	for _, declared := range file.Decls {
		general, ok := declared.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range general.Specs {
			if spec, ok := spec.(*ast.TypeSpec); ok {
				found[spec.Name.Name] = declaration{file: file, typeSpec: spec}
			}
		}
	}
	return found
}

func (declaration declaration) spec() ast.Expr {
	if declaration.typeSpec == nil {
		return nil
	}
	return declaration.typeSpec.Type
}

func (declaration declaration) embedsRecord() bool {
	shape, ok := declaration.spec().(*ast.StructType)
	if !ok {
		return false
	}
	for _, field := range shape.Fields.List {
		selector, ok := field.Type.(*ast.SelectorExpr)
		if !ok || len(field.Names) > 0 || selector.Sel.Name != "Record" {
			continue
		}
		if name, ok := selector.X.(*ast.Ident); ok && name.Name == importName(declaration.file, dataPath) {
			return true
		}
	}
	return false
}

func (declaration declaration) label() (field, key string) {
	labels := map[string]string{}
	first := ""
	for _, candidate := range declaration.spec().(*ast.StructType).Fields.List {
		kind, ok := candidate.Type.(*ast.Ident)
		if !ok || kind.Name != "string" || candidate.Tag == nil || len(candidate.Names) != 1 {
			continue
		}
		tag, err := strconv.Unquote(candidate.Tag.Value)
		if err != nil {
			continue
		}
		key, _, _ := strings.Cut(reflect.StructTag(tag).Get("bson"), ",")
		if key == "" || key == "-" {
			continue
		}
		labels[candidate.Names[0].Name] = key
		first = cmp.Or(first, candidate.Names[0].Name)
	}
	for _, name := range append(slices.Clone(preferredLabels), first) {
		if key := labels[name]; key != "" {
			return name, key
		}
	}
	return "ID.String()", "id"
}

func importName(file *ast.File, wanted string) string {
	for _, spec := range file.Imports {
		if imported, err := strconv.Unquote(spec.Path.Value); err != nil || imported != wanted {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return path.Base(wanted)
	}
	return ""
}
