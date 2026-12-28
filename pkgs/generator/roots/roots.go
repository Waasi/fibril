package roots

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/models"
)

func Files(root, module string, database models.Database) ([]models.File, error) {
	var files []models.File
	for _, kind := range kinds {
		members, err := findMembers(root, kind)
		if err != nil {
			return nil, err
		}
		rendered, err := kind.render(values{Module: module, Members: members})
		if err != nil {
			return nil, err
		}
		files = append(files, rendered...)
	}
	if database == models.NoDatabase {
		return files, nil
	}
	rendered, err := databaseFiles(root, module)
	return append(files, rendered...), err
}

func (kind kind) render(values values) ([]models.File, error) {
	return renderGenerated("templates/"+kind.folder, kind.folder, values)
}

func renderGenerated(source, folder string, values any) ([]models.File, error) {
	subtree, err := fs.Sub(templates, source)
	if err != nil {
		return nil, err
	}
	files, err := engine.Render(subtree, values)
	for index := range files {
		files[index].Path = path.Join(folder, files[index].Path)
		files[index].Content = append([]byte(generatedHeader), files[index].Content...)
		files[index].Update = true
	}
	return files, err
}

func findMembers(root string, kind kind) ([]member, error) {
	entries, err := os.ReadDir(filepath.Join(root, kind.folder))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var members []member
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		typeName, err := findType(filepath.Join(root, kind.folder, entry.Name(), "types.go"), entry.Name()+kind.suffix)
		if err != nil {
			return nil, err
		}
		if typeName != "" {
			members = append(members, member{
				Package: entry.Name(),
				Field:   strings.TrimSuffix(typeName, kind.suffix),
				Type:    typeName,
			})
		}
	}
	return members, nil
}

func findType(path, wanted string) (string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, declaration := range file.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range general.Specs {
			if spec, ok := spec.(*ast.TypeSpec); ok && strings.EqualFold(spec.Name.Name, wanted) {
				return spec.Name.Name, nil
			}
		}
	}
	return "", nil
}

func DatabasePaths(database models.Database) []string {
	if database == models.NoDatabase {
		return nil
	}
	return []string{"pkgs/db/migrations/all.go", "pkgs/mongo/models.go", "types/models.go", "types/typestest/models.go"}
}

func Paths(folders ...string) []string {
	var paths []string
	for _, folder := range folders {
		paths = append(paths, folder+"/new.go", folder+"/types.go")
	}
	return paths
}
