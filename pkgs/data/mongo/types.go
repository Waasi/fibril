package mongo

import (
	driver "go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/models/auth"
)

type Store[T any, PT data.Model[T]] struct {
	collection *driver.Collection
}

type History struct {
	collection *driver.Collection
}

type Sessions struct {
	collection *driver.Collection
	settings   auth.Settings
}

type rotations struct {
	Sessions
}

type Passwords struct {
	collection *driver.Collection
}

type ResetTokens struct {
	collection *driver.Collection
}

type Database struct {
	*driver.Database
}
