package mongo

import (
	"context"
	"maps"
	"math"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
)

func (store Store[T, PT]) Collection() *driver.Collection {
	return store.collection
}

func (store Store[T, PT]) EnsureIndexes(ctx context.Context, fields ...string) error {
	var indexes []driver.IndexModel
	for _, field := range fields {
		indexes = append(indexes, index(field, options.Index()))
	}
	return createIndexes(ctx, store.collection, indexes...)
}

func (store Store[T, PT]) EnsureUniqueIndexes(ctx context.Context, fields ...string) error {
	var indexes []driver.IndexModel
	for _, field := range fields {
		indexes = append(indexes, index(field, options.Index().SetUnique(true).SetPartialFilterExpression(hasValue(field))))
	}
	return createIndexes(ctx, store.collection, indexes...)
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
	if slices.ContainsFunc(changes, func(change bson.E) bool { return change.Key == documents.UpdatedAtField }) {
		return update, nil
	}
	var record data.Record
	record.StampUpdated(now)
	stamped := bson.M{}
	maps.Copy(stamped, update)
	stamped["$set"] = append(changes, bson.E{Key: documents.UpdatedAtField, Value: record.UpdatedAt})
	return stamped, nil
}

func convert(source any, target *bson.D) error {
	content, err := documents.Encode(source)
	if err != nil {
		return err
	}
	return bson.Unmarshal(content, target)
}

func index(field string, settings *options.IndexOptionsBuilder) driver.IndexModel {
	return driver.IndexModel{Keys: bson.D{{Key: field, Value: 1}}, Options: settings}
}

func hasText(field string) bson.D {
	return bson.D{{Key: field, Value: bson.D{{Key: "$gt", Value: ""}}}}
}

func hasValue(field string) bson.D {
	isDate := bson.D{{Key: field, Value: bson.D{{Key: "$gte", Value: bson.DateTime(math.MinInt64)}}}}
	isID := bson.D{{Key: field, Value: bson.D{{Key: "$gte", Value: bson.NilObjectID}}}}
	isNumber := bson.D{{Key: field, Value: bson.D{{Key: "$gte", Value: math.Inf(-1)}}}}
	isOther := bson.D{{Key: field, Value: bson.D{{Key: "$type", Value: bson.A{bson.TypeBoolean, bson.TypeBinary, bson.TypeEmbeddedDocument}}}}}
	return bson.D{{Key: "$or", Value: bson.A{hasText(field), isID, isNumber, isDate, isOther}}}
}

func createIndexes(ctx context.Context, collection *driver.Collection, indexes ...driver.IndexModel) error {
	if len(indexes) == 0 {
		return nil
	}
	_, err := collection.Indexes().CreateMany(ctx, indexes)
	return err
}
