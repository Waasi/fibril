package roots

import (
	"go/ast"

	"github.com/waasi/fibril/pkgs/models"
)

type kind struct {
	folder string
	suffix string
}

type member struct {
	Package string
	Field   string
	Type    string
}

type Model struct {
	Package      string
	Type         string
	Label        string
	LabelKey     string
	HasInterface bool
	Finders      []string
}

type declaration struct {
	file     *ast.File
	typeSpec *ast.TypeSpec
}

type finderValues struct {
	Model
	Finder string
}

type databaseValues struct {
	Module     string
	Models     []Model
	Migrations []models.Migration
}

type values struct {
	Module  string
	Members []member
}
