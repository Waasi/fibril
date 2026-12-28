package toolchain

import (
	"context"
	"io"
)

type Runner struct {
	Dir         string
	Environment []string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
}

type Requirements struct {
	Root      string
	GoVersion string
	Templ     bool
	Tools     []string
	Database  func(ctx context.Context) error
	Compose   bool
}

type Check struct {
	Name   string
	Detail string
	Fix    string
}
