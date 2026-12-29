package tokens

import (
	"cmp"
	"fmt"

	"github.com/go-jose/go-jose/v4"
)

func New(settings Settings) (Keys, error) {
	name := cmp.Or(settings.Algorithm, HS256)
	algorithm, isKnown := algorithms[name]
	if !isKnown {
		return Keys{}, invalid("Algorithm", "the algorithm must be %s, %s or %s, not %q", HS256, EdDSA, RS256, name)
	}
	lifetime := cmp.Or(settings.Lifetime, DefaultLifetime)
	if lifetime < 0 || lifetime > longestLifetime {
		return Keys{}, invalid("Lifetime", "access tokens can last at most %s, not %s", longestLifetime, lifetime)
	}
	if settings.Issuer == "" {
		return Keys{}, invalid("Issuer", "access tokens need an issuer, such as the address of the app")
	}
	current, err := parseKey(settings.Key, settings.KeyID)
	if err == nil && (current.Algorithm != string(algorithm) || !canSign(current)) {
		err = fmt.Errorf("it is not a private %s key", name)
	}
	if err != nil {
		return Keys{}, invalid("Key", "%w. This command prints one that works:\n  %s", err, commands[name])
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: current.Key}, new(jose.SignerOptions).WithType("JWT").WithHeader("kid", current.KeyID))
	if err != nil {
		return Keys{}, invalid("Key", "%w", err)
	}
	keys := Keys{issuer: settings.Issuer, lifetime: lifetime, signer: signer, accepted: []jose.JSONWebKey{verifying(current)}, algorithms: []jose.SignatureAlgorithm{algorithm}}
	if settings.PreviousKey == "" {
		return keys, nil
	}
	previous, err := parseKey(settings.PreviousKey, settings.PreviousKeyID)
	if err != nil {
		return Keys{}, invalid("PreviousKey", "%w", err)
	}
	if previous.KeyID == current.KeyID {
		return Keys{}, invalid("PreviousKey", "the previous key has the ID of the current one, %s", current.KeyID)
	}
	keys.accepted = append(keys.accepted, verifying(previous))
	keys.algorithms = append(keys.algorithms, jose.SignatureAlgorithm(previous.Algorithm))
	return keys, nil
}

func invalid(name, problem string, values ...any) error {
	return InvalidSetting{Name: name, Err: fmt.Errorf(problem, values...)}
}
