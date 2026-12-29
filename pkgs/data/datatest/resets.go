package datatest

import (
	"context"
	"maps"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/records"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (tokens ResetTokens) Create(ctx context.Context, reset auth.ResetToken) (string, error) {
	token, record, err := records.NewResetToken(reset)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	tokens.requested.mutex.Lock()
	defer tokens.requested.mutex.Unlock()
	tokens.requested.records[record.Selector] = record
	return token, nil
}

func (tokens ResetTokens) Consume(ctx context.Context, token string) (auth.ResetToken, error) {
	if err := ctx.Err(); err != nil {
		return auth.ResetToken{}, err
	}
	selector, secret := records.SplitToken(token)
	tokens.requested.mutex.Lock()
	defer tokens.requested.mutex.Unlock()
	record, exists := tokens.requested.records[selector]
	if !exists || !record.Accepts(secret, time.Now()) {
		return auth.ResetToken{}, data.ErrNotFound
	}
	delete(tokens.requested.records, selector)
	return record.Reset(), nil
}

func (tokens ResetTokens) DeleteUser(ctx context.Context, userID data.ID) error {
	if err := records.CheckUser(userID); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	tokens.requested.mutex.Lock()
	defer tokens.requested.mutex.Unlock()
	maps.DeleteFunc(tokens.requested.records, func(_ string, record records.ResetToken) bool {
		return keyOf(record.UserID) == keyOf(userID)
	})
	return nil
}
