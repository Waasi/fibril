package mongo

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
	"github.com/waasi/fibril/pkgs/data/internal/records"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (sessions Sessions) CreateIndexes(ctx context.Context) error {
	err := createIndexes(ctx, sessions.collection,
		index(records.FamilyField, options.Index()),
		index(records.UserField, options.Index()),
		index(records.ExpiresField, options.Index().SetExpireAfterSeconds(0).SetPartialFilterExpression(bson.D{{Key: records.InvalidatedField, Value: nil}})),
	)
	if err != nil {
		return err
	}
	seconds := int32(sessions.settings.Retention / time.Second)
	err = createIndexes(ctx, sessions.collection, index(records.InvalidatedField, options.Index().SetExpireAfterSeconds(seconds)))
	var refused driver.CommandError
	if !errors.As(err, &refused) || !refused.HasErrorCode(indexOptionsConflict) {
		return err
	}
	return sessions.collection.Database().RunCommand(ctx, bson.D{
		{Key: "collMod", Value: sessions.collection.Name()},
		{Key: "index", Value: bson.D{
			{Key: "keyPattern", Value: bson.D{{Key: records.InvalidatedField, Value: 1}}},
			{Key: "expireAfterSeconds", Value: seconds},
		}},
	}).Err()
}

func (sessions Sessions) Create(ctx context.Context, session auth.Session) (auth.Session, error) {
	created, record, err := records.NewSession(session, sessions.settings.Retention)
	if err != nil {
		return auth.Session{}, err
	}
	if _, err := sessions.collection.InsertOne(ctx, record); err != nil {
		return auth.Session{}, err
	}
	return created, nil
}

func (sessions Sessions) Find(ctx context.Context, id string) (auth.Session, error) {
	return sessionOf(id, sessions.collection.FindOne(ctx, bson.D{{Key: documents.IDField, Value: records.Digest(id)}}))
}

func (sessions Sessions) Extend(ctx context.Context, id string, expiresAt time.Time) (auth.Session, error) {
	if err := records.CheckExpiry(expiresAt, sessions.settings.Retention); err != nil {
		return auth.Session{}, err
	}
	update := bson.D{{Key: "$max", Value: bson.D{{Key: records.ExpiresField, Value: expiresAt}}}}
	after := options.FindOneAndUpdate().SetReturnDocument(options.After)
	return sessionOf(id, sessions.collection.FindOneAndUpdate(ctx, active(documents.IDField, records.Digest(id)), update, after))
}

func (sessions Sessions) Rotate(ctx context.Context, refreshToken string, expiresAt time.Time) (auth.Session, error) {
	return records.Rotate(ctx, rotations{sessions}, refreshToken, expiresAt, sessions.settings.GraceWindow)
}

func (sessions Sessions) Invalidate(ctx context.Context, id string) error {
	changed, err := sessions.invalidate(ctx, documents.IDField, records.Digest(id))
	if err == nil && changed == 0 {
		return data.ErrNotFound
	}
	return err
}

func (sessions Sessions) InvalidateFamily(ctx context.Context, familyID string) error {
	if err := records.CheckFamily(familyID); err != nil {
		return err
	}
	return sessions.invalidateUntilNoneIsActive(ctx, records.FamilyField, familyID)
}

func (sessions Sessions) InvalidateUser(ctx context.Context, userID data.ID) error {
	if err := records.CheckUser(userID); err != nil {
		return err
	}
	return sessions.invalidateUntilNoneIsActive(ctx, records.UserField, userID)
}

func (sessions Sessions) Active(ctx context.Context, userID data.ID) ([]auth.Session, error) {
	if err := records.CheckUser(userID); err != nil {
		return nil, err
	}
	newestFirst := options.Find().SetSort(bson.D{{Key: records.CreatedField, Value: -1}})
	cursor, err := sessions.collection.Find(ctx, active(records.UserField, userID), newestFirst)
	if err != nil {
		return nil, err
	}
	var found []records.Session
	if err := cursor.All(ctx, &found); err != nil {
		return nil, err
	}
	signedIn := make([]auth.Session, 0, len(found))
	for _, record := range found {
		signedIn = append(signedIn, record.Session(""))
	}
	return signedIn, nil
}

func (sessions Sessions) invalidateUntilNoneIsActive(ctx context.Context, field string, value any) error {
	for {
		if _, err := sessions.invalidate(ctx, field, value); err != nil {
			return err
		}
		remaining := sessions.collection.FindOne(ctx, active(field, value)).Err()
		if errors.Is(remaining, driver.ErrNoDocuments) {
			return nil
		}
		if remaining != nil {
			return remaining
		}
	}
}

func (sessions Sessions) invalidate(ctx context.Context, field string, value any) (int64, error) {
	update := bson.D{{Key: "$set", Value: bson.D{{Key: records.InvalidatedField, Value: time.Now()}}}}
	result, err := sessions.collection.UpdateMany(ctx, active(field, value), update)
	if err != nil {
		return 0, err
	}
	return result.ModifiedCount, nil
}

func (sessions rotations) Record(ctx context.Context, id string) (records.Session, error) {
	return decode[records.Session](sessions.collection.FindOne(ctx, bson.D{{Key: documents.IDField, Value: records.Digest(id)}}))
}

func (sessions rotations) Replace(ctx context.Context, id, replacement string) error {
	update := bson.D{{Key: "$set", Value: bson.D{{Key: records.InvalidatedField, Value: time.Now()}, {Key: records.ReplacementField, Value: replacement}}}}
	result, err := sessions.collection.UpdateOne(ctx, active(documents.IDField, records.Digest(id)), update)
	if err == nil && result.ModifiedCount == 0 {
		return data.ErrNotFound
	}
	return err
}

func active(field string, value any) bson.D {
	return bson.D{
		{Key: field, Value: value},
		{Key: records.InvalidatedField, Value: nil},
		{Key: records.ExpiresField, Value: bson.D{{Key: "$gt", Value: time.Now()}}},
	}
}

func sessionOf(id string, result *driver.SingleResult) (auth.Session, error) {
	record, err := decode[records.Session](result)
	if err != nil {
		return auth.Session{}, err
	}
	return record.Session(id), nil
}
