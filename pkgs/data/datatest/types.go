package datatest

import (
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
)

type Store[T any, PT data.Model[T]] struct {
	contents *contents
}

type contents struct {
	mutex     sync.RWMutex
	documents map[data.ID]bson.Raw
}

type match func(document bson.Raw) bool

type sortKey struct {
	path       string
	descending bool
}
