package forms

import (
	"context"
	"reflect"

	"github.com/waasi/fibril/pkgs/data"
)

type State struct {
	values   entries
	errors   data.FieldErrors
	messages map[string]string
}

type Submission[T any] struct {
	ContentType string
	Body        []byte
	Document    T
	Save        func(ctx context.Context, document T) (T, error)
	Invalid     func(document T, state State) error
	Saved       func(saved T) error
}

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Choices struct {
	Options []Option `json:"options"`
	HasMore bool     `json:"hasMore"`
}

type Problem struct {
	Field   string
	Message string
}

type field struct {
	name  string
	index []int
}

type entries struct {
	texts  map[string][]string
	counts map[string]int
	filled map[string]bool
}

type decoder struct {
	values entries
	errors data.FieldErrors
}

type shape struct {
	document   reflect.Type
	checkboxes map[string]bool
}

type formReader struct {
	shape     shape
	decoder   decoder
	unchanged entries
	present   map[string]bool
	rows      int
}

type jsonReader struct {
	errors data.FieldErrors
	rows   int
}

type scalarDecoder func(value reflect.Value, text string) error

type savedFiles map[savedFile]data.File

type savedFile struct {
	field string
	key   string
}
