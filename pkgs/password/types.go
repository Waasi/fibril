package password

import (
	"context"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
	"github.com/waasi/fibril/pkgs/password/tokens"
)

type Accounts[User any] interface {
	IDOf(user User) models.ID
	EmailOf(user User) string
	FindByID(ctx context.Context, id models.ID) (User, error)
	FindByEmail(ctx context.Context, email string) (User, error)
	Create(ctx context.Context, email string) (User, error)
	ChangeEmail(ctx context.Context, user User, email string) (User, error)
	Delete(ctx context.Context, id models.ID) error
}

type Stores[User any] struct {
	Accounts    Accounts[User]
	Passwords   auth.Passwords
	ResetTokens auth.ResetTokens
	Sessions    auth.Sessions
}

type Settings struct {
	Address         string
	ResetPath       string
	SessionLifetime time.Duration
	ResetLifetime   time.Duration
	MinimumLength   int
	Cost            Cost
}

type TokenProvider[User any] struct {
	provider Provider[User]
	keys     tokens.Keys
	check    string
}

type Cost struct {
	Memory  uint32
	Passes  uint32
	Threads uint8
}

type Hasher struct {
	cost  Cost
	slots chan struct{}
}

type Provider[User any] struct {
	stores   Stores[User]
	settings Settings
	hasher   Hasher
	decoy    string
	isSecure bool
}

type parsedHash struct {
	cost Cost
	salt []byte
	key  []byte
}
