package clerk

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	sdk "github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwt"

	"github.com/waasi/fibril/pkgs/clerk/clerkpage"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (provider Provider[User]) Authenticate(ctx context.Context, credentials auth.Credentials) (auth.Identity[User], error) {
	token, kind := credentials.Bearer, auth.APISession
	if token == "" && provider.settings.ReadsCookie {
		token, kind = credentials.Cookies[SessionCookie], auth.PageSession
	}
	if token == "" {
		return auth.Identity[User]{}, models.ErrNotFound
	}
	claims, err := provider.verify(ctx, token)
	if err != nil {
		return auth.Identity[User]{}, err
	}
	user, err := provider.accounts.FindByClerkID(ctx, claims.Subject)
	if errors.Is(err, models.ErrNotFound) {
		user, err = provider.sync(ctx, claims.Subject)
	}
	if err != nil {
		return auth.Identity[User]{}, err
	}
	return auth.Identity[User]{User: user, Session: auth.Session{
		ID:        claims.SessionID,
		FamilyID:  claims.SessionID,
		UserID:    provider.accounts.IDOf(user),
		Kind:      kind,
		CreatedAt: time.Unix(*claims.IssuedAt, 0),
		ExpiresAt: time.Unix(*claims.Expiry, 0).Add(clockDifference),
	}}, nil
}

func (provider Provider[User]) Page() clerkpage.Settings {
	return provider.page
}

func (provider Provider[User]) verify(ctx context.Context, token string) (*sdk.SessionClaims, error) {
	decoded, err := jwt.Decode(ctx, &jwt.DecodeParams{Token: token})
	if err != nil || !isSessionToken(decoded) {
		return nil, models.ErrNotFound
	}
	key, err := provider.keys.find(ctx, decoded.KeyID)
	if errors.Is(err, errUnknownKey) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	claims, err := jwt.Verify(ctx, &jwt.VerifyParams{
		Token:                   token,
		JWK:                     key,
		Leeway:                  clockDifference,
		ProxyURL:                &provider.settings.Issuer,
		AuthorizedPartyHandler:  provider.accepts,
		CustomClaimsConstructor: func(context.Context) any { return &sessionStatus{} },
	})
	if err != nil || claims.Subject == "" || claims.SessionID == "" || claims.Expiry == nil || claims.IssuedAt == nil {
		return nil, models.ErrNotFound
	}
	if status, isStatus := claims.Custom.(*sessionStatus); isStatus && status.Status == pendingSession {
		return nil, models.ErrNotFound
	}
	return claims, nil
}

func (provider Provider[User]) accepts(party string) bool {
	if party == "" {
		return provider.settings.AcceptsMissingParty
	}
	if slices.Contains(provider.settings.AuthorizedParties, party) {
		return true
	}
	slog.Warn("a Clerk session was refused because its page is not an authorized party", "party", party)
	return false
}

func isSessionToken(token *sdk.UnverifiedToken) bool {
	return (token.Category == "" || token.Category == jwt.SessionTokenCategory) && !strings.HasSuffix(token.Type, accessTokenType)
}
