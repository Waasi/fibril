package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data/internal/documents"
	"github.com/waasi/fibril/pkgs/data/migrate"
)

func (history History) Applied(ctx context.Context) ([]migrate.Applied, error) {
	cursor, err := history.collection.Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: documents.IDField, Value: 1}}))
	if err != nil {
		return nil, err
	}
	var applied []migrate.Applied
	return applied, cursor.All(ctx, &applied)
}

func (history History) Record(ctx context.Context, applied migrate.Applied) error {
	_, err := history.collection.InsertOne(ctx, applied)
	return err
}

func (history History) Forget(ctx context.Context, version int64) error {
	_, err := history.collection.DeleteOne(ctx, bson.D{{Key: documents.IDField, Value: version}})
	return err
}
