package engine

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"strings"
	"text/template"

	"github.com/waasi/fibril/pkgs/models"
)

func Render(templates fs.FS, values any) ([]models.File, error) {
	var files []models.File
	err := fs.WalkDir(templates, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		source, err := fs.ReadFile(templates, path)
		if err != nil {
			return err
		}
		file, err := renderFile(path, string(source), values)
		if err != nil {
			return err
		}
		files = append(files, file)
		return nil
	})
	return files, err
}

func Format(path string, content []byte) ([]byte, error) {
	if !strings.HasSuffix(path, ".go") {
		return content, nil
	}
	formatted, err := format.Source(content)
	if err != nil {
		return nil, fmt.Errorf("format %s: %w", path, err)
	}
	return formatted, nil
}

func renderFile(path, source string, values any) (models.File, error) {
	target, err := execute(path, strings.TrimSuffix(path, templateSuffix), values)
	if err != nil {
		return models.File{}, err
	}
	content, err := execute(path, source, values)
	if err != nil {
		return models.File{}, err
	}
	formatted, err := Format(target, []byte(content))
	if err != nil {
		return models.File{}, err
	}
	return models.File{
		Path:       target,
		Content:    formatted,
		Executable: strings.HasPrefix(content, "#!"),
	}, nil
}

func execute(name, source string, values any) (string, error) {
	parsed, err := template.New(name).Delims("[%", "%]").Option("missingkey=error").Parse(source)
	if err != nil {
		return "", err
	}
	var result bytes.Buffer
	if err := parsed.Execute(&result, values); err != nil {
		return "", err
	}
	return result.String(), nil
}
