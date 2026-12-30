package files

import (
	"context"
	"reflect"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage"
)

type Store[T any] interface {
	Create(ctx context.Context, document T) (T, error)
	FindByID(ctx context.Context, id models.ID) (T, error)
	UpdateByID(ctx context.Context, id models.ID, document T) (T, error)
	DeleteByID(ctx context.Context, id models.ID) error
}

type Files[T any] struct {
	storage  storage.Storage
	settings storage.Settings
	rules    map[string]rule
}

type Request struct {
	Field string `json:"field"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Size  int64  `json:"size"`
}

type Accepted struct {
	Types   string
	Maximum int64
}

type rule struct {
	types      []string
	maximum    int64
	isPublic   bool
	isDownload bool
}

type place struct {
	field string
	path  string
}

type documentField struct {
	name     string
	declared reflect.StructField
}

type refusedFiles map[string]string

type savedFile struct {
	field string
	key   string
}

type changes struct {
	kept    []string
	uploads []string
	refused refusedFiles
	failure error
}
