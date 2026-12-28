package datatest

import "errors"

var errDuplicate = errors.New("a document with this ID already exists")
