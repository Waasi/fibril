package datatest

import (
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/records"
	"github.com/waasi/fibril/pkgs/models/auth"
)

type Store[T any, PT data.Model[T]] struct {
	contents *contents
}

type contents struct {
	mutex     sync.RWMutex
	documents map[data.ID]bson.Raw
}

type SignedIn[User any] struct {
	User User
	ID   data.ID
}

type Sessions struct {
	signedIn *signedIn
	settings auth.Settings
}

type rotations struct {
	Sessions
}

type signedIn struct {
	mutex   sync.Mutex
	records map[string]records.Session
}

type Passwords struct {
	saved *savedPasswords
}

type savedPasswords struct {
	mutex   sync.Mutex
	records map[data.ID]records.Password
}

type ResetTokens struct {
	requested *requestedResets
}

type requestedResets struct {
	mutex   sync.Mutex
	records map[string]records.ResetToken
}

type match func(document bson.Raw) bool

type sortKey struct {
	path       string
	descending bool
}
