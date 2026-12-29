package records

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func NewPassword(userID data.ID, hash string) (Password, error) {
	if err := CheckUser(userID); err != nil {
		return Password{}, err
	}
	if hash == "" {
		return Password{}, ErrNoHash
	}
	return Password{userID, hash}, nil
}

func NewResetToken(reset auth.ResetToken) (string, ResetToken, error) {
	if err := CheckUser(reset.UserID); err != nil {
		return "", ResetToken{}, err
	}
	if reset.Email == "" || !reset.ExpiresAt.After(time.Now()) {
		return "", ResetToken{}, fmt.Errorf("%w: it needs an email and an expiry in the future", auth.ErrInvalidToken)
	}
	selector, secret := rand.Text(), rand.Text()
	return selector + tokenSeparator + secret, ResetToken{
		Selector:  selector,
		Digest:    Digest(secret),
		UserID:    reset.UserID,
		Email:     reset.Email,
		ExpiresAt: Timestamp(reset.ExpiresAt),
	}, nil
}

func NewSession(session auth.Session, retention time.Duration) (auth.Session, Session, error) {
	now := time.Now()
	if session.Kind != auth.PageSession && session.Kind != auth.APISession {
		return auth.Session{}, Session{}, fmt.Errorf("%w: unknown kind %q", auth.ErrInvalidSession, session.Kind)
	}
	if err := CheckUser(session.UserID); err != nil {
		return auth.Session{}, Session{}, err
	}
	if err := CheckExpiry(session.ExpiresAt, retention); err != nil {
		return auth.Session{}, Session{}, err
	}
	id := rand.Text()
	record := Session{
		Digest:    Digest(id),
		FamilyID:  cmp.Or(session.FamilyID, rand.Text()),
		UserID:    session.UserID,
		Kind:      session.Kind,
		CreatedAt: Timestamp(now),
		ExpiresAt: Timestamp(session.ExpiresAt),
	}
	if session.Kind == auth.PageSession {
		return record.Session(id), record, nil
	}
	secret := rand.Text()
	record.Refresh = Digest(secret)
	created := record.Session(id)
	created.RefreshToken = id + tokenSeparator + secret
	return created, record, nil
}
