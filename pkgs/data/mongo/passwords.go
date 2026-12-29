package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
	"github.com/waasi/fibril/pkgs/data/internal/records"
)

func (passwords Passwords) Find(ctx context.Context, userID data.ID) (string, error) {
	if err := records.CheckUser(userID); err != nil {
		return "", err
	}
	record, err := decode[records.Password](passwords.collection.FindOne(ctx, bson.D{{Key: documents.IDField, Value: userID}}))
	return record.Hash, err
}

func (passwords Passwords) Save(ctx context.Context, userID data.ID, hash string) error {
	record, err := records.NewPassword(userID, hash)
	if err != nil {
		return err
	}
	_, err = passwords.collection.ReplaceOne(ctx, bson.D{{Key: documents.IDField, Value: userID}}, record, options.Replace().SetUpsert(true))
	return err
}

func (passwords Passwords) Replace(ctx context.Context, userID data.ID, current, replacement string) error {
	record, err := records.NewPassword(userID, replacement)
	if err != nil {
		return err
	}
	unchanged := bson.D{{Key: documents.IDField, Value: userID}, {Key: records.HashField, Value: current}}
	result, err := passwords.collection.ReplaceOne(ctx, unchanged, record)
	if err == nil && result.MatchedCount == 0 {
		return data.ErrNotFound
	}
	return err
}
