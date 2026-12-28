package datatest

import (
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/records"
)

type Store[T any, PT data.Model[T]] struct {
	contents *contents
}

type contents struct {
	mutex     sync.RWMutex
	documents map[data.ID]bson.Raw
}

type Sessions struct {
	signedIn *signedIn
}

type signedIn struct {
	mutex   sync.Mutex
	records map[string]records.Session
}

type match func(document bson.Raw) bool

type sortKey struct {
	path       string
	descending bool
}
