package clerk

import (
	"context"
	"net/http"
	"sync"
	"time"

	sdk "github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/user"

	"github.com/waasi/fibril/pkgs/clerk/clerkpage"
	"github.com/waasi/fibril/pkgs/models"
)

type Settings struct {
	Issuer              string
	SecretKey           string
	PublishableKey      string
	WebhookSecret       string
	AuthorizedParties   []string
	AcceptsMissingParty bool
	ReadsCookie         bool
	Client              *http.Client
}

type InvalidSetting struct {
	Name string
	Err  error
}

type Accounts[User any] interface {
	IDOf(user User) models.ID
	FindByClerkID(ctx context.Context, clerkID string) (User, error)
	SaveClerkUser(ctx context.Context, clerkID, email string) (User, error)
	DeleteByClerkID(ctx context.Context, clerkID string) error
}

type Provider[User any] struct {
	accounts   Accounts[User]
	settings   Settings
	keys       *keyring
	users      *user.Client
	webhookKey []byte
	page       clerkpage.Settings
}

type keyring struct {
	fetch     func(ctx context.Context) (*sdk.JSONWebKeySet, error)
	mutex     sync.Mutex
	known     map[string]*sdk.JSONWebKey
	running   chan struct{}
	fetchedAt time.Time
	failure   error
}

type sessionStatus struct {
	Status string `json:"sts"`
}

type event struct {
	Type string `json:"type"`
	Data struct {
		ID string `json:"id"`
	} `json:"data"`
}
