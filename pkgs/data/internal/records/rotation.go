package records

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func Rotate(ctx context.Context, sessions Rotations, token string, expiresAt time.Time, graceWindow time.Duration) (auth.Session, error) {
	id, secret := SplitToken(token)
	current, err := sessions.Record(ctx, id)
	if err != nil {
		return auth.Session{}, err
	}
	if !current.acceptsRefresh(secret) {
		return auth.Session{}, data.ErrNotFound
	}
	if !current.InvalidatedAt.IsZero() {
		return repeat(ctx, sessions, token, graceWindow)
	}
	if !current.Session(id).IsActive(time.Now()) {
		return auth.Session{}, data.ErrNotFound
	}
	replacement, err := sessions.Create(ctx, auth.Session{FamilyID: current.FamilyID, UserID: current.UserID, Kind: current.Kind, ExpiresAt: expiresAt})
	if err != nil {
		return auth.Session{}, err
	}
	sealed, err := seal(secret, replacement.RefreshToken)
	if err != nil {
		return auth.Session{}, errors.Join(err, undo(ctx, sessions, replacement.ID))
	}
	err = sessions.Replace(ctx, id, sealed)
	if err == nil {
		return replacement, nil
	}
	if errors.Is(err, data.ErrNotFound) {
		if err := undo(ctx, sessions, replacement.ID); err != nil {
			return auth.Session{}, err
		}
		return repeat(ctx, sessions, token, graceWindow)
	}
	isReplaced, unread := hasReplacement(ctx, sessions, id, sealed)
	switch {
	case unread != nil:
		return auth.Session{}, errors.Join(err, unread)
	case isReplaced:
		return replacement, nil
	}
	return auth.Session{}, errors.Join(err, undo(ctx, sessions, replacement.ID))
}

func hasReplacement(ctx context.Context, sessions Rotations, id, sealed string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	record, err := sessions.Record(ctx, id)
	return record.Replacement == sealed, err
}

func repeat(ctx context.Context, sessions Rotations, token string, graceWindow time.Duration) (auth.Session, error) {
	for {
		id, secret := SplitToken(token)
		used, err := sessions.Record(ctx, id)
		if err != nil {
			return auth.Session{}, err
		}
		session := used.Session(id)
		if session.IsActive(time.Now()) {
			session.RefreshToken = token
			return session, nil
		}
		if used.InvalidatedAt.IsZero() {
			return auth.Session{}, data.ErrNotFound
		}
		if used.Replacement == "" || time.Since(used.InvalidatedAt) > graceWindow {
			if err := sessions.InvalidateFamily(ctx, used.FamilyID); err != nil {
				return auth.Session{}, err
			}
			if used.Replacement == "" {
				return auth.Session{}, data.ErrNotFound
			}
			return auth.Session{}, auth.ErrReusedToken
		}
		if token, err = open(secret, used.Replacement); err != nil {
			return auth.Session{}, err
		}
	}
}

func undo(ctx context.Context, sessions Rotations, id string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	if err := sessions.Invalidate(ctx, id); err != nil && !errors.Is(err, data.ErrNotFound) {
		return fmt.Errorf("%w: %w", ErrNotUndone, err)
	}
	return nil
}

func (record Session) acceptsRefresh(secret string) bool {
	return subtle.ConstantTimeCompare([]byte(record.Refresh), []byte(Digest(secret))) == 1
}

func seal(secret, token string) (string, error) {
	lock, err := lockOf(secret)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(lock.Seal(nil, nil, []byte(token), nil)), nil
}

func open(secret, sealed string) (string, error) {
	lock, err := lockOf(secret)
	if err != nil {
		return "", err
	}
	content, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrBrokenSeal, err)
	}
	token, err := lock.Open(nil, nil, content, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrBrokenSeal, err)
	}
	return string(token), nil
}

func lockOf(secret string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, sealPurpose, sealKeyLength)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
