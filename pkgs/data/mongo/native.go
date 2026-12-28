package mongo

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data"
)

func (store Store[T, PT]) Collection() *driver.Collection {
	return store.collection
}

func (store Store[T, PT]) EnsureIndexes(ctx context.Context, fields ...string) error {
	if len(fields) == 0 {
		return nil
	}
	var indexes []driver.IndexModel
	for _, field := range fields {
		indexes = append(indexes, driver.IndexModel{Keys: bson.D{{Key: field, Value: 1}}})
	}
	_, err := store.collection.Indexes().CreateMany(ctx, indexes)
	return err
}

func (store Store[T, PT]) Aggregate(ctx context.Context, pipeline driver.Pipeline) ([]bson.M, error) {
	cursor, err := store.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	var results []bson.M
	return results, cursor.All(ctx, &results)
}

func (store Store[T, PT]) Stream(ctx context.Context, pipeline driver.Pipeline, settings ...options.Lister[options.ChangeStreamOptions]) (*driver.ChangeStream, error) {
	return store.collection.Watch(ctx, pipeline, settings...)
}

func (store Store[T, PT]) Modify(ctx context.Context, id data.ID, update bson.M) (T, error) {
	var none T
	filter, err := byID(id)
	if err != nil {
		return none, err
	}
	stamped, err := stampUpdate(update, time.Now())
	if err != nil {
		return none, err
	}
	return store.findAndUpdate(ctx, filter, stamped)
}

func stampUpdate(update bson.M, now time.Time) (bson.M, error) {
	changes := bson.D{}
	if update["$set"] != nil {
		if err := convert(update["$set"], &changes); err != nil {
			return nil, err
		}
	}
	if slices.ContainsFunc(changes, func(change bson.E) bool { return change.Key == updatedAtField }) {
		return update, nil
	}
	var record data.Record
	record.StampUpdated(now)
	stamped := bson.M{}
	maps.Copy(stamped, update)
	stamped["$set"] = append(changes, bson.E{Key: updatedAtField, Value: record.UpdatedAt})
	return stamped, nil
}

func convert(source any, target *bson.D) error {
	var content bytes.Buffer
	encoder := bson.NewEncoder(bson.NewDocumentWriter(&content))
	encoder.SetRegistry(registry)
	if err := encoder.Encode(source); err != nil {
		return err
	}
	return bson.Unmarshal(content.Bytes(), target)
}
