package models

import (
	"net/url"
	"time"
)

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

type StoredFile struct {
	Key        string    `json:"key" bson:"key"`
	Name       string    `json:"name" bson:"name"`
	Size       int64     `json:"size" bson:"size"`
	Type       string    `json:"type" bson:"type"`
	UploadedAt time.Time `json:"uploadedAt" bson:"uploadedAt"`
	URL        string    `json:"url,omitempty" bson:"-"`
}

type FileRequest struct {
	Method      string
	Path        string
	Parameters  url.Values
	ContentType string
	Body        func() []byte
}

type FileAnswer struct {
	Status   int
	Problem  string
	Location string
	File     string
	Headers  map[string]string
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
