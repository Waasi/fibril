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
	Cookie  Cookie
}

type Cookie struct {
	Value     string
	ExpiresAt time.Time
	IsSecure  bool
}

type ResetToken struct {
	UserID    models.ID
	Email     string
	ExpiresAt time.Time
}

type ResetTokens interface {
	Create(ctx context.Context, reset ResetToken) (string, error)
	Consume(ctx context.Context, token string) (ResetToken, error)
	DeleteUser(ctx context.Context, userID models.ID) error
}

type Passwords interface {
	Find(ctx context.Context, userID models.ID) (string, error)
	Save(ctx context.Context, userID models.ID, hash string) error
	Replace(ctx context.Context, userID models.ID, current, replacement string) error
}

type Reset struct {
	Email string
	Link  string
}

type PasswordSignIn interface {
	SignUp(ctx context.Context, email, password string) (Cookie, error)
	SignIn(ctx context.Context, email, password string) (Cookie, error)
	SignOut(ctx context.Context, session Session) (Cookie, error)
	RequestReset(ctx context.Context, email string, deliver func(ctx context.Context, reset Reset) error) error
	ResetPassword(ctx context.Context, token, password string) error
	ChangePassword(ctx context.Context, session Session, current, replacement string) (Cookie, error)
	ChangeEmail(ctx context.Context, session Session, password, email string) (Cookie, error)
}

type FieldError struct {
	Field   string
	Message string
}

type Authenticator[User any] interface {
	Authenticate(ctx context.Context, credentials Credentials) (Identity[User], error)
}
