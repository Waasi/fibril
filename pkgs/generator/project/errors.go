package project

import "errors"

var (
	ErrNoProject  = errors.New("no fibril.json here or in any parent folder: run this inside a project created with fibril new")
	ErrNoDatabase = errors.New("this project has no database: create one that does with fibril new <name> --db mongo")
)
