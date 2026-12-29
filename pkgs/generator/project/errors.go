package project

import "errors"

var (
	ErrNoProject  = errors.New("no fibril.json here or in any parent folder: run this inside a project created with fibril new")
	ErrOldFibril  = errors.New("this project uses an older fibril than the code this command writes")
	ErrNoDatabase = errors.New("this project has no database: create one that does with fibril new <name> --db mongo")
	errNoObject   = errors.New("it must be a JSON object")
)
