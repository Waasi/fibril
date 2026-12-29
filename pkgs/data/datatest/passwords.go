package datatest

import (
	"context"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/records"
)

func (passwords Passwords) Find(ctx context.Context, userID data.ID) (string, error) {
	if err := records.CheckUser(userID); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	passwords.saved.mutex.Lock()
	defer passwords.saved.mutex.Unlock()
	record, exists := passwords.saved.records[keyOf(userID)]
	if !exists {
		return "", data.ErrNotFound
	}
	return record.Hash, nil
}

func (passwords Passwords) Save(ctx context.Context, userID data.ID, hash string) error {
	return passwords.change(ctx, userID, hash, func(records.Password) error { return nil })
}

func (passwords Passwords) Replace(ctx context.Context, userID data.ID, current, replacement string) error {
	return passwords.change(ctx, userID, replacement, func(stored records.Password) error {
		if stored.Hash != current || current == "" {
			return data.ErrNotFound
		}
		return nil
	})
}

func (passwords Passwords) change(ctx context.Context, userID data.ID, hash string, check func(stored records.Password) error) error {
	record, err := records.NewPassword(userID, hash)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	passwords.saved.mutex.Lock()
	defer passwords.saved.mutex.Unlock()
	if err := check(passwords.saved.records[keyOf(userID)]); err != nil {
		return err
	}
	passwords.saved.records[keyOf(userID)] = record
	return nil
}
