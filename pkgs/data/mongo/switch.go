package mongo

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data/internal/documents"
	"github.com/waasi/fibril/pkgs/data/internal/records"
)

func DropUniqueIndex(ctx context.Context, collection *driver.Collection, field string) error {
	specifications, err := collection.Indexes().ListSpecifications(ctx)
	if err != nil {
		return err
	}
	for _, specification := range specifications {
		var keys bson.D
		if err := bson.Unmarshal(specification.KeysDocument, &keys); err != nil {
			return err
		}
		if len(keys) != 1 || keys[0].Key != field || specification.Unique == nil || !*specification.Unique {
			continue
		}
		if err := collection.Indexes().DropOne(ctx, specification.Name); err != nil {
			return err
		}
	}
	return nil
}

func EndLinkedSignIns(ctx context.Context, database Database, users *driver.Collection, linkField string) error {
	cursor, err := users.Find(ctx, hasText(linkField), options.Find().SetProjection(bson.D{{Key: documents.IDField, Value: 1}}))
	if err != nil {
		return err
	}
	defer func() { _ = cursor.Close(ctx) }()
	for cursor.Next(ctx) {
		if err := endSignIn(ctx, database, cursor.Current.Lookup(documents.IDField)); err != nil {
			return err
		}
	}
	if err := cursor.Err(); err != nil {
		return err
	}
	_, err = database.Collection(sessionsCollection).DeleteMany(ctx, bson.D{})
	return err
}

func endSignIn(ctx context.Context, database Database, userID bson.RawValue) error {
	_, passwordErr := database.Collection(passwordsCollection).DeleteOne(ctx, bson.D{{Key: documents.IDField, Value: userID}})
	_, resetErr := database.Collection(resetsCollection).DeleteMany(ctx, bson.D{{Key: records.UserField, Value: userID}})
	return errors.Join(passwordErr, resetErr)
}
