package password_test

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

type member struct {
	ID    models.ID
	Email string
}

type table[Key comparable, Value any] struct {
	mutex  sync.Mutex
	values map[Key]Value
}

type members struct{ *table[models.ID, member] }

type savedPasswords struct{ *table[models.ID, string] }

type savedTokens struct {
	*table[string, auth.ResetToken]
}

type savedSessions struct {
	auth.Sessions
	*table[string, auth.Session]
}

func newTable[Key comparable, Value any]() *table[Key, Value] {
	return &table[Key, Value]{values: map[Key]Value{}}
}

func newID() models.ID {
	content := make([]byte, 12)
	_, _ = rand.Read(content)
	return models.ID(hex.EncodeToString(content))
}

func (table *table[Key, Value]) find(key Key) (Value, error) {
	table.mutex.Lock()
	defer table.mutex.Unlock()
	value, exists := table.values[key]
	if !exists {
		return value, models.ErrNotFound
	}
	return value, nil
}

func (table *table[Key, Value]) change(change func(values map[Key]Value) error) error {
	table.mutex.Lock()
	defer table.mutex.Unlock()
	return change(table.values)
}

func (members members) IDOf(user member) models.ID { return user.ID }

func (members members) EmailOf(user member) string { return user.Email }

func (members members) FindByID(_ context.Context, id models.ID) (member, error) {
	return members.find(id)
}

func (members members) FindByEmail(_ context.Context, email string) (member, error) {
	var found member
	err := members.change(func(values map[models.ID]member) error {
		for _, user := range values {
			if user.Email == email {
				found = user
				return nil
			}
		}
		return models.ErrNotFound
	})
	return found, err
}

func (members members) Create(ctx context.Context, email string) (member, error) {
	return members.ChangeEmail(ctx, member{ID: newID()}, email)
}

func (members members) ChangeEmail(_ context.Context, user member, email string) (member, error) {
	user.Email = email
	err := members.change(func(values map[models.ID]member) error {
		for _, other := range values {
			if other.Email == email {
				return models.ErrDuplicate
			}
		}
		values[user.ID] = user
		return nil
	})
	return user, err
}

func (members members) Delete(_ context.Context, id models.ID) error {
	return members.change(func(values map[models.ID]member) error {
		delete(values, id)
		return nil
	})
}

func (passwords savedPasswords) Find(_ context.Context, userID models.ID) (string, error) {
	return passwords.find(userID)
}

func (passwords savedPasswords) Save(_ context.Context, userID models.ID, hash string) error {
	return passwords.change(func(values map[models.ID]string) error {
		values[userID] = hash
		return nil
	})
}

func (passwords savedPasswords) Replace(_ context.Context, userID models.ID, current, replacement string) error {
	return passwords.change(func(values map[models.ID]string) error {
		if values[userID] != current {
			return models.ErrNotFound
		}
		values[userID] = replacement
		return nil
	})
}

func (tokens savedTokens) Create(_ context.Context, reset auth.ResetToken) (string, error) {
	token := rand.Text()
	err := tokens.change(func(values map[string]auth.ResetToken) error {
		values[token] = reset
		return nil
	})
	return token, err
}

func (tokens savedTokens) Consume(_ context.Context, token string) (auth.ResetToken, error) {
	var reset auth.ResetToken
	err := tokens.change(func(values map[string]auth.ResetToken) error {
		found, exists := values[token]
		if !exists || time.Now().After(found.ExpiresAt) {
			return models.ErrNotFound
		}
		reset = found
		delete(values, token)
		return nil
	})
	return reset, err
}

func (tokens savedTokens) DeleteUser(_ context.Context, userID models.ID) error {
	return tokens.change(func(values map[string]auth.ResetToken) error {
		for token, reset := range values {
			if reset.UserID == userID {
				delete(values, token)
			}
		}
		return nil
	})
}

func (sessions savedSessions) Create(_ context.Context, session auth.Session) (auth.Session, error) {
	session.ID, session.FamilyID, session.CreatedAt = rand.Text(), cmp.Or(session.FamilyID, rand.Text()), time.Now()
	if session.Kind == auth.APISession {
		session.RefreshToken = "refresh " + session.ID
	}
	err := sessions.change(func(values map[string]auth.Session) error {
		values[session.ID] = session
		return nil
	})
	return session, err
}

func (sessions savedSessions) Find(_ context.Context, id string) (auth.Session, error) {
	return sessions.find(id)
}

func (sessions savedSessions) Extend(_ context.Context, id string, expiresAt time.Time) (auth.Session, error) {
	return sessions.update(id, func(session *auth.Session) { session.ExpiresAt = expiresAt })
}

func (sessions savedSessions) Invalidate(_ context.Context, id string) error {
	_, err := sessions.update(id, func(session *auth.Session) { session.InvalidatedAt = time.Now() })
	return err
}

func (sessions savedSessions) Rotate(ctx context.Context, refreshToken string, expiresAt time.Time) (auth.Session, error) {
	id, isRefresh := strings.CutPrefix(refreshToken, "refresh ")
	current, err := sessions.find(id)
	if err != nil || !isRefresh {
		return auth.Session{}, models.ErrNotFound
	}
	if err := sessions.Invalidate(ctx, id); errors.Is(err, models.ErrNotFound) {
		if err := sessions.InvalidateFamily(ctx, current.FamilyID); err != nil {
			return auth.Session{}, err
		}
		return auth.Session{}, auth.ErrReusedToken
	}
	current.ExpiresAt = expiresAt
	return sessions.Create(ctx, current)
}

func (sessions savedSessions) InvalidateFamily(ctx context.Context, familyID string) error {
	return sessions.change(func(values map[string]auth.Session) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for id, session := range values {
			if session.FamilyID == familyID && session.IsActive(time.Now()) {
				session.InvalidatedAt = time.Now()
				values[id] = session
			}
		}
		return nil
	})
}

func (sessions savedSessions) InvalidateUser(ctx context.Context, userID models.ID) error {
	active, err := sessions.Active(ctx, userID)
	if err != nil {
		return err
	}
	for _, session := range active {
		if err := sessions.Invalidate(ctx, session.ID); err != nil {
			return err
		}
	}
	return nil
}

func (sessions savedSessions) Active(_ context.Context, userID models.ID) ([]auth.Session, error) {
	var active []auth.Session
	err := sessions.change(func(values map[string]auth.Session) error {
		for _, session := range values {
			if session.UserID == userID && session.IsActive(time.Now()) {
				active = append(active, session)
			}
		}
		return nil
	})
	return active, err
}

func (sessions savedSessions) update(id string, update func(session *auth.Session)) (auth.Session, error) {
	var updated auth.Session
	err := sessions.change(func(values map[string]auth.Session) error {
		session := values[id]
		if !session.IsActive(time.Now()) {
			return models.ErrNotFound
		}
		update(&session)
		values[id], updated = session, session
		return nil
	})
	return updated, err
}
