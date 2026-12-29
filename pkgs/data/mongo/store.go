package mongo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (store Store[T, PT]) Create(ctx context.Context, document T) (T, error) {
	var none T
	if err := documents.Validate(document); err != nil {
		return none, err
	}
	base := PT(&document).Base()
	if base.ID.IsZero() {
		base.ID = data.ID(bson.NewObjectID().Hex())
	}
	base.StampCreated(time.Now())
	if _, err := store.collection.InsertOne(ctx, document); err != nil {
		return none, duplicate(err)
	}
	return document, nil
}

func (store Store[T, PT]) Find(ctx context.Context, query data.Query) (data.Page[T], error) {
	filter, err := filterOf(query)
	if err != nil {
		return data.Page[T]{}, err
	}
	sort, err := sortOf(query)
	if err != nil {
		return data.Page[T]{}, err
	}
	total, err := store.collection.CountDocuments(ctx, filter)
	if err != nil {
		return data.Page[T]{}, err
	}
	offset, limit := query.Window()
	if offset >= total {
		return data.NewPage[T](nil, total, query), nil
	}
	cursor, err := store.collection.Find(ctx, filter, options.Find().SetSort(sort).SetSkip(offset).SetLimit(limit))
	if err != nil {
		return data.Page[T]{}, err
	}
	var items []T
	if err := cursor.All(ctx, &items); err != nil {
		return data.Page[T]{}, err
	}
	return data.NewPage(items, total, query), nil
}

func (store Store[T, PT]) FindOne(ctx context.Context, query data.Query) (T, error) {
	var none T
	filter, err := filterOf(query)
	if err != nil {
		return none, err
	}
	sort, err := sortOf(query)
	if err != nil {
		return none, err
	}
	return decode[T](store.collection.FindOne(ctx, filter, options.FindOne().SetSort(sort)))
}

func (store Store[T, PT]) FindByID(ctx context.Context, id data.ID) (T, error) {
	var none T
	filter, err := byID(id)
	if err != nil {
		return none, err
	}
	return decode[T](store.collection.FindOne(ctx, filter))
}

func (store Store[T, PT]) Count(ctx context.Context, query data.Query) (int64, error) {
	filter, err := filterOf(query)
	if err != nil {
		return 0, err
	}
	return store.collection.CountDocuments(ctx, filter)
}

func (store Store[T, PT]) UpdateByID(ctx context.Context, id data.ID, document T) (T, error) {
	var none T
	filter, err := byID(id)
	if err != nil {
		return none, err
	}
	if err := documents.Validate(document); err != nil {
		return none, err
	}
	PT(&document).Base().StampUpdated(time.Now())
	replacement := bson.D{{Key: "$mergeObjects", Value: bson.A{
		bson.D{{Key: "$literal", Value: document}},
		bson.D{{Key: documents.IDField, Value: "$" + documents.IDField}, {Key: documents.CreatedAtField, Value: "$" + documents.CreatedAtField}},
	}}}
	return store.findAndUpdate(ctx, filter, driver.Pipeline{{{Key: "$replaceWith", Value: replacement}}})
}

func (store Store[T, PT]) DeleteByID(ctx context.Context, id data.ID) error {
	filter, err := byID(id)
	if err != nil {
		return err
	}
	result, err := store.collection.DeleteOne(ctx, filter)
	if err != nil {
		return err
	}
	if _, isAccount := any(PT(new(T))).(auth.Account); isAccount {
		if err := deleteSignIn(ctx, store.collection.Database(), id); err != nil {
			return err
		}
	}
	if result.DeletedCount == 0 {
		return data.ErrNotFound
	}
	return nil
}

func (store Store[T, PT]) findAndUpdate(ctx context.Context, filter bson.D, update any) (T, error) {
	return decode[T](store.collection.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetReturnDocument(options.After)))
}

func byID(id data.ID) (bson.D, error) {
	native, err := documents.ObjectID(id)
	return bson.D{{Key: documents.IDField, Value: native}}, err
}

func decode[T any](result *driver.SingleResult) (T, error) {
	var document T
	err := result.Decode(&document)
	if errors.Is(err, driver.ErrNoDocuments) {
		return document, data.ErrNotFound
	}
	return document, duplicate(err)
}

func duplicate(err error) error {
	if driver.IsDuplicateKeyError(err) {
		return fmt.Errorf("%w: %w", data.ErrDuplicate, err)
	}
	return err
}
