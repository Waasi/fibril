package records

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (record Session) Session(id string) auth.Session {
	return auth.Session{
		ID:            id,
		FamilyID:      record.FamilyID,
		UserID:        record.UserID,
		Kind:          record.Kind,
		CreatedAt:     record.CreatedAt,
		ExpiresAt:     record.ExpiresAt,
		InvalidatedAt: record.InvalidatedAt,
	}
}

func Rotate(ctx context.Context, sessions auth.Sessions, id string, expiresAt time.Time) (auth.Session, error) {
	current, err := sessions.Find(ctx, id)
	if err != nil {
		return auth.Session{}, err
	}
	if !current.IsActive(time.Now()) {
		return auth.Session{}, data.ErrNotFound
	}
	replacement, err := sessions.Create(ctx, auth.Session{FamilyID: current.FamilyID, UserID: current.UserID, Kind: current.Kind, ExpiresAt: expiresAt})
	if err != nil {
		return auth.Session{}, err
	}
	if err := sessions.Invalidate(ctx, id); err != nil {
		return auth.Session{}, errors.Join(err, undo(ctx, sessions, replacement.ID))
	}
	return replacement, nil
}

func Digest(id string) string {
	digest := sha256.Sum256([]byte(id))
	return hex.EncodeToString(digest[:])
}

func Timestamp(moment time.Time) time.Time {
	return moment.UTC().Truncate(time.Millisecond)
}

func CheckExpiry(expiresAt time.Time, retention time.Duration) error {
	if expiresAt.IsZero() {
		return fmt.Errorf("%w: it needs an expiry", auth.ErrInvalidSession)
	}
	if time.Until(expiresAt) > retention {
		return fmt.Errorf("%w: it can't last longer than sessions are kept, %s", auth.ErrInvalidSession, retention)
	}
	return nil
}

func CheckFamily(familyID string) error {
	if familyID == "" {
		return fmt.Errorf("%w: it needs a family", auth.ErrInvalidSession)
	}
	return nil
}

func CheckUser(userID data.ID) error {
	if _, err := documents.ObjectID(userID); err != nil {
		return fmt.Errorf("%w: user %s", auth.ErrInvalidSession, err.Error())
	}
	return nil
}

func undo(ctx context.Context, sessions auth.Sessions, id string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	if err := sessions.Invalidate(ctx, id); err != nil && !errors.Is(err, data.ErrNotFound) {
		return fmt.Errorf("%w: %w", ErrNotUndone, err)
	}
	return nil
}
