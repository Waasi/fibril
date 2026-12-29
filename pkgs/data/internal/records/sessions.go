package records

import (
	"crypto/sha256"
	"encoding/hex"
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
