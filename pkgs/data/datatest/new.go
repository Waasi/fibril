package datatest

import (
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
)

func NewStore[T any, PT data.Model[T]]() Store[T, PT] {
	return Store[T, PT]{&contents{documents: map[data.ID]bson.Raw{}}}
}
