package mongo

import (
	"fmt"

	driver "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
)

func NewStore[T any, PT data.Model[T]](database Database, collection string) Store[T, PT] {
	return Store[T, PT]{database.Collection(collection)}
}

func NewHistory(database Database) History {
	return History{database.Collection(historyCollection)}
}

func NewDatabase(address, name string) (Database, error) {
	client, err := driver.Connect(options.Client().
		ApplyURI(address).
		SetRegistry(documents.Registry).
		SetBSONOptions(&options.BSONOptions{DefaultDocumentMap: true}))
	if err != nil {
		return Database{}, fmt.Errorf("%w at %s: %w", ErrUnreachable, hostsOf(address), err)
	}
	return Database{client.Database(name)}, nil
}
