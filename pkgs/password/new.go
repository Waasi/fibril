package password

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"runtime"
	"strings"

	"github.com/waasi/fibril/pkgs/models/auth"
	"github.com/waasi/fibril/pkgs/password/tokens"
)

func NewHasher(cost Cost) (Hasher, error) {
	return NewHasherWith(Argon2id, cost)
}

func NewHasherWith(algorithm string, cost Cost) (Hasher, error) {
	scheme, isKnown := schemes[cmp.Or(algorithm, Argon2id)]
	if !isKnown {
		return Hasher{}, InvalidSetting{Name: "Algorithm", Err: fmt.Errorf("%w: passwords are hashed with %s, %s or %s, not %q", ErrInvalidSettings, Argon2id, Bcrypt, PBKDF2, algorithm)}
	}
	cost = cmp.Or(cost, scheme.defaultCost())
	if err := scheme.check(cost); err != nil {
		return Hasher{}, InvalidSetting{Name: "Cost", Err: err}
	}
	return Hasher{scheme: scheme, cost: cost, slots: make(chan struct{}, runtime.GOMAXPROCS(0))}, nil
}

func New[User any](stores Stores[User], settings Settings) (Provider[User], error) {
	settings.ResetPath = cmp.Or(settings.ResetPath, DefaultResetPath)
	settings.SessionLifetime = cmp.Or(settings.SessionLifetime, auth.DefaultLifetime)
	settings.ResetLifetime = cmp.Or(settings.ResetLifetime, DefaultResetLifetime)
	settings.MinimumLength = cmp.Or(settings.MinimumLength, DefaultMinimumLength)
	if settings.SessionLifetime < 0 || settings.ResetLifetime < 0 || settings.MinimumLength < 0 || settings.MinimumLength > maximumLength {
		return Provider[User]{}, fmt.Errorf("%w: lifetimes and lengths must be positive, and passwords at most %d characters long", ErrInvalidSettings, maximumLength)
	}
	if path, err := url.Parse(settings.ResetPath); err != nil || path.Path != settings.ResetPath || !strings.HasPrefix(settings.ResetPath, "/") {
		return Provider[User]{}, fmt.Errorf("%w: the path of the reset page must look like %s, not %q", ErrInvalidSettings, DefaultResetPath, settings.ResetPath)
	}
	address, err := parseAddress(settings.Address)
	if err != nil {
		return Provider[User]{}, err
	}
	hasher, err := NewHasherWith(settings.Algorithm, settings.Cost)
	if err != nil {
		return Provider[User]{}, err
	}
	if settings.Algorithm == Bcrypt && settings.MinimumLength > maximumBcryptLength {
		return Provider[User]{}, InvalidSetting{Name: "Algorithm", Err: fmt.Errorf("%w: bcrypt only reads %d bytes, so passwords can't need %d characters", ErrInvalidSettings, maximumBcryptLength, settings.MinimumLength)}
	}
	decoy, err := hasher.Hash(context.Background(), rand.Text())
	if err != nil {
		return Provider[User]{}, err
	}
	return Provider[User]{stores: stores, settings: settings, hasher: hasher, decoy: decoy, isSecure: address.Scheme == "https"}, nil
}

func NewTokens[User any](provider Provider[User], keys tokens.Keys, check string) (TokenProvider[User], error) {
	check = cmp.Or(check, CheckAlways)
	if check != CheckAlways && check != CheckOnRefresh {
		return TokenProvider[User]{}, tokens.InvalidSetting{Name: "Check", Err: fmt.Errorf("%w: sessions are checked %q or on %q, not %q", ErrInvalidSettings, CheckAlways, CheckOnRefresh, check)}
	}
	return TokenProvider[User]{provider: provider, keys: keys, check: check}, nil
}

func parseAddress(address string) (*url.URL, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("%w: the address of the app must look like https://example.com, not %q", ErrInvalidSettings, address)
	}
	if parsed.Scheme != "https" && (parsed.Scheme != "http" || !isLocal(parsed.Hostname())) {
		return nil, fmt.Errorf("%w: the address of the app must start with https:// outside local development, not %q", ErrInvalidSettings, address)
	}
	return parsed, nil
}
