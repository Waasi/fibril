package mongo

import (
	driver "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data"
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
		SetRegistry(registry).
		SetBSONOptions(&options.BSONOptions{DefaultDocumentMap: true}))
	if err != nil {
		return Database{}, err
	}
	return Database{client.Database(name)}, nil
}
