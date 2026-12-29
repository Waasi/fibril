package mongo

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
	"github.com/waasi/fibril/pkgs/data/internal/records"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (tokens ResetTokens) CreateIndexes(ctx context.Context) error {
	return createIndexes(ctx, tokens.collection,
		index(records.UserField, options.Index()),
		index(records.ExpiresField, options.Index().SetExpireAfterSeconds(0)),
	)
}

func (tokens ResetTokens) Create(ctx context.Context, reset auth.ResetToken) (string, error) {
	token, record, err := records.NewResetToken(reset)
	if err != nil {
		return "", err
	}
	if _, err := tokens.collection.InsertOne(ctx, record); err != nil {
		return "", err
	}
	return token, nil
}

func (tokens ResetTokens) Consume(ctx context.Context, token string) (auth.ResetToken, error) {
	selector, secret := records.SplitToken(token)
	record, err := decode[records.ResetToken](tokens.collection.FindOne(ctx, bson.D{{Key: documents.IDField, Value: selector}}))
	if err != nil {
		return auth.ResetToken{}, err
	}
	if !record.Accepts(secret, time.Now()) {
		return auth.ResetToken{}, data.ErrNotFound
	}
	result, err := tokens.collection.DeleteOne(ctx, bson.D{{Key: documents.IDField, Value: selector}, {Key: records.DigestField, Value: record.Digest}})
	if err != nil {
		return auth.ResetToken{}, err
	}
	if result.DeletedCount == 0 {
		return auth.ResetToken{}, data.ErrNotFound
	}
	return record.Reset(), nil
}

func (tokens ResetTokens) DeleteUser(ctx context.Context, userID data.ID) error {
	if err := records.CheckUser(userID); err != nil {
		return err
	}
	_, err := tokens.collection.DeleteMany(ctx, bson.D{{Key: records.UserField, Value: userID}})
	return err
}
