package mongo

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	driver "go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
	"github.com/waasi/fibril/pkgs/data/internal/records"
)

func deleteSignIn(ctx context.Context, database *driver.Database, userID data.ID) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	var err error
	for range cleanupAttempts {
		if err = deleteRecords(ctx, database, userID); err == nil {
			return nil
		}
	}
	return err
}

func deleteRecords(ctx context.Context, database *driver.Database, userID data.ID) error {
	isText := bson.D{{Key: "$type", Value: "string"}}
	ofUser := bson.D{{Key: records.UserField, Value: userID}, {Key: documents.IDField, Value: isText}}
	_, passwordErr := database.Collection(passwordsCollection).DeleteOne(ctx, bson.D{{Key: documents.IDField, Value: userID}, {Key: records.HashField, Value: isText}})
	_, resetErr := database.Collection(resetsCollection).DeleteMany(ctx, ofUser)
	_, sessionErr := database.Collection(sessionsCollection).DeleteMany(ctx, ofUser)
	return errors.Join(passwordErr, resetErr, sessionErr)
}
