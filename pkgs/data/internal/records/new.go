package records

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/waasi/fibril/pkgs/models/auth"
)

func NewSession(session auth.Session, retention time.Duration) (string, Session, error) {
	now := time.Now()
	if session.Kind != auth.PageSession && session.Kind != auth.APISession {
		return "", Session{}, fmt.Errorf("%w: unknown kind %q", auth.ErrInvalidSession, session.Kind)
	}
	if err := CheckUser(session.UserID); err != nil {
		return "", Session{}, err
	}
	if err := CheckExpiry(session.ExpiresAt, retention); err != nil {
		return "", Session{}, err
	}
	id := rand.Text()
	return id, Session{
		Digest:    Digest(id),
		FamilyID:  cmp.Or(session.FamilyID, rand.Text()),
		UserID:    session.UserID,
		Kind:      session.Kind,
		CreatedAt: Timestamp(now),
		ExpiresAt: Timestamp(session.ExpiresAt),
	}, nil
}
