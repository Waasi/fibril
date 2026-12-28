package project

import "errors"

var ErrNoProject = errors.New("no fibril.json here or in any parent folder: run this inside a project created with fibril new")
