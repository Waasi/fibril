package tokens

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (keys Keys) Issue(session auth.Session) (string, time.Duration, error) {
	now := time.Now()
	lifetime := min(keys.lifetime, session.ExpiresAt.Sub(now))
	token, err := jwt.Signed(keys.signer).Claims(claims{
		Claims: jwt.Claims{
			Issuer:   keys.issuer,
			Subject:  session.UserID.String(),
			ID:       session.ID,
			IssuedAt: jwt.NewNumericDate(now),
			Expiry:   jwt.NewNumericDate(now.Add(lifetime)),
		},
		FamilyID: session.FamilyID,
	}).Serialize()
	return token, lifetime, err
}

func (keys Keys) Verify(token string) (auth.Session, error) {
	parsed, err := jwt.ParseSigned(token, keys.algorithms)
	if err != nil {
		return auth.Session{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	header := parsed.Headers[0]
	index := slices.IndexFunc(keys.accepted, func(key jose.JSONWebKey) bool { return key.KeyID == header.KeyID && key.Algorithm == header.Algorithm })
	if index < 0 {
		return auth.Session{}, fmt.Errorf("%w: no %s key has the ID %q", ErrInvalidToken, header.Algorithm, header.KeyID)
	}
	var found claims
	if err := parsed.Claims(keys.accepted[index].Key, &found); err != nil {
		return auth.Session{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if err := found.ValidateWithLeeway(jwt.Expected{Issuer: keys.issuer}, clockDifference); err != nil {
		return auth.Session{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if found.Expiry == nil || found.IssuedAt == nil || found.ID == "" || found.Subject == "" || found.FamilyID == "" {
		return auth.Session{}, fmt.Errorf("%w: a claim is missing", ErrInvalidToken)
	}
	return auth.Session{
		ID:        found.ID,
		FamilyID:  found.FamilyID,
		UserID:    models.ID(found.Subject),
		Kind:      auth.APISession,
		CreatedAt: found.IssuedAt.Time(),
		ExpiresAt: found.Expiry.Time(),
	}, nil
}

func (keys Keys) Public() (json.RawMessage, error) {
	shared := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{}}
	for _, key := range keys.accepted {
		if key.Algorithm != string(jose.HS256) {
			shared.Keys = append(shared.Keys, key)
		}
	}
	if len(shared.Keys) == 0 {
		return nil, models.ErrNotFound
	}
	return json.Marshal(shared)
}
