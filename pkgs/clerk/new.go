package clerk

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	sdk "github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwks"
	"github.com/clerk/clerk-sdk-go/v2/user"

	"github.com/waasi/fibril/pkgs/clerk/clerkpage"
)

func New[User any](accounts Accounts[User], settings Settings) (Provider[User], error) {
	settings.Issuer = strings.TrimSuffix(settings.Issuer, "/")
	if !isIssuer(settings.Issuer) {
		return Provider[User]{}, invalid("Issuer", "it must be the Frontend API URL in Clerk's dashboard, such as https://your-app.clerk.accounts.dev, or the URL of your proxy to it")
	}
	if !strings.HasPrefix(settings.SecretKey, secretKeyPrefix) {
		return Provider[User]{}, invalid("SecretKey", "it must be the secret key in Clerk's dashboard, which starts with sk_")
	}
	page, err := newPage(settings)
	if err != nil {
		return Provider[User]{}, err
	}
	if len(settings.AuthorizedParties) == 0 && !settings.AcceptsMissingParty {
		return Provider[User]{}, invalid("AuthorizedParties", "list the addresses of your pages, such as https://example.com: without them, every token is refused")
	}
	for _, party := range settings.AuthorizedParties {
		if !isOrigin(party) {
			return Provider[User]{}, invalid("AuthorizedParties", "an address must be like https://example.com, without a path, not %q", party)
		}
	}
	webhookKey, err := decodeWebhookSecret(settings.WebhookSecret)
	if err != nil {
		return Provider[User]{}, InvalidSetting{Name: "WebhookSecret", Err: err}
	}
	config := &sdk.ClientConfig{BackendConfig: sdk.BackendConfig{Key: &settings.SecretKey, HTTPClient: settings.Client}}
	return Provider[User]{
		accounts:   accounts,
		settings:   settings,
		keys:       newKeyring(jwks.NewClient(config)),
		users:      user.NewClient(config),
		webhookKey: webhookKey,
		page:       page,
	}, nil
}

func newPage(settings Settings) (clerkpage.Settings, error) {
	if settings.PublishableKey == "" && !settings.ReadsCookie {
		return clerkpage.Settings{}, nil
	}
	page, err := clerkpage.New(settings.PublishableKey, settings.Issuer)
	if err != nil {
		return clerkpage.Settings{}, InvalidSetting{Name: "PublishableKey", Err: err}
	}
	if secret, public := modeOf(settings.SecretKey), modeOf(settings.PublishableKey); secret != public {
		return clerkpage.Settings{}, invalid("SecretKey", "it is a %s key, and the publishable key is a %s key: copy both from the same Clerk instance", secret, public)
	}
	return page, nil
}

func newKeyring(client *jwks.Client) *keyring {
	return &keyring{fetch: func(ctx context.Context) (*sdk.JSONWebKeySet, error) {
		return client.Get(ctx, &jwks.GetParams{})
	}}
}

func modeOf(key string) string {
	_, rest, _ := strings.Cut(key, "_")
	mode, _, _ := strings.Cut(rest, "_")
	return mode
}

func isOrigin(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" && address == parsed.Scheme+"://"+parsed.Host
}

func isIssuer(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && address == "https://"+parsed.Host+parsed.EscapedPath()
}

func decodeWebhookSecret(secret string) ([]byte, error) {
	if secret == "" {
		return nil, nil
	}
	encoded, hasPrefix := strings.CutPrefix(secret, secretPrefix)
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || !hasPrefix || len(key) == 0 {
		return nil, errors.New("it must be the signing secret of the webhook endpoint in Clerk's dashboard, which starts with " + secretPrefix)
	}
	return key, nil
}

func invalid(name, problem string, values ...any) error {
	return InvalidSetting{Name: name, Err: fmt.Errorf(problem, values...)}
}
