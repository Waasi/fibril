package auth

import (
	"context"
	"time"

	"github.com/waasi/fibril/pkgs/models"
)

type Kind string

type Session struct {
	ID            string    `json:"-" xml:"-"`
	FamilyID      string    `json:"familyId"`
	UserID        models.ID `json:"userId"`
	Kind          Kind      `json:"kind"`
	CreatedAt     time.Time `json:"createdAt"`
	ExpiresAt     time.Time `json:"expiresAt"`
	InvalidatedAt time.Time `json:"invalidatedAt,omitzero"`
}

type Sessions interface {
	Create(ctx context.Context, session Session) (Session, error)
	Find(ctx context.Context, id string) (Session, error)
	Extend(ctx context.Context, id string, expiresAt time.Time) (Session, error)
	Rotate(ctx context.Context, id string, expiresAt time.Time) (Session, error)
	Invalidate(ctx context.Context, id string) error
	InvalidateFamily(ctx context.Context, familyID string) error
	InvalidateUser(ctx context.Context, userID models.ID) error
	Active(ctx context.Context, userID models.ID) ([]Session, error)
}

type Settings struct {
	RefreshLifetime time.Duration
	Retention       time.Duration
}

type Credentials struct {
	Bearer  string
	Cookies map[string]string
}

type Identity[User any] struct {
	User    User
	Session Session
}

type Authenticator[User any] interface {
	Authenticate(ctx context.Context, credentials Credentials) (Identity[User], error)
}
