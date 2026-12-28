package mongo

import (
	driver "go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/waasi/fibril/pkgs/data"
)

type Store[T any, PT data.Model[T]] struct {
	collection *driver.Collection
}

type History struct {
	collection *driver.Collection
}

type Database struct {
	*driver.Database
}
