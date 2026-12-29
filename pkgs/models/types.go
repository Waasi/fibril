package models

type Format string

type Database string

type ID string

type Migration struct {
	Version int64
	Name    string
}

type Resource struct {
	name       string
	collection string
}

type Action struct {
	name     string
	resource Resource
}

type Email struct {
	name string
}

type Route struct {
	Method string
	Path   string
}

type RouteInfo struct {
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Handler     string   `json:"handler"`
	Middlewares []string `json:"middlewares"`
}

type File struct {
	Path       string
	Content    []byte
	Executable bool
	Update     bool
}

type Report struct {
	Created     []string
	Updated     []string
	Overwritten []string
	Skipped     []string
	Deleted     []string
}

type Config struct {
	Formats      []Format `json:"formats"`
	Database     Database `json:"db,omitempty"`
	PublicWrites []string `json:"publicWrites,omitempty"`
}

type conventionalAction struct {
	view   string
	method string
	member bool
}

type BadRequest struct {
	Cause error
}
