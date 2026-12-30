package files

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

var ErrTag = errors.New("invalid file tag")

func (refused refusedFiles) Error() string {
	return strings.Join(slices.Sorted(maps.Values(refused)), " ")
}

func (refused refusedFiles) FieldErrors() map[string]string {
	return refused
}
