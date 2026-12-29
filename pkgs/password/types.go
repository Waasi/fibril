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
	Algorithm       string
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
	scheme scheme
	cost   Cost
	slots  chan struct{}
}

type InvalidSetting struct {
	Name string
	Err  error
}

type scheme interface {
	prefix() string
	defaultCost() Cost
	check(cost Cost) error
	hash(password string, cost Cost) (string, error)
	verify(hash, password string) (bool, error)
	isCurrent(hash string, cost Cost) bool
}

type argon2idScheme struct{}

type bcryptScheme struct{}

type pbkdf2Scheme struct{}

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
