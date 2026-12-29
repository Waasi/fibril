package password

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
	"github.com/waasi/fibril/pkgs/password/tokens"
)

func (provider TokenProvider[User]) Authenticate(ctx context.Context, credentials auth.Credentials) (auth.Identity[User], error) {
	if credentials.Bearer == "" {
		return provider.provider.Authenticate(ctx, credentials)
	}
	session, err := provider.keys.Verify(credentials.Bearer)
	if errors.Is(err, tokens.ErrInvalidToken) {
		return auth.Identity[User]{}, models.ErrNotFound
	}
	if err != nil {
		return auth.Identity[User]{}, err
	}
	if provider.check == CheckAlways {
		if err := provider.checkSession(ctx, session); err != nil {
			return auth.Identity[User]{}, err
		}
	}
	user, err := provider.provider.stores.Accounts.FindByID(ctx, session.UserID)
	if err != nil {
		return auth.Identity[User]{}, err
	}
	return auth.Identity[User]{User: user, Session: session}, nil
}

func (provider TokenProvider[User]) SignUp(ctx context.Context, email, password string) (auth.Tokens, error) {
	return provider.asTokens(provider.provider.signUp(ctx, auth.APISession, email, password))
}

func (provider TokenProvider[User]) SignIn(ctx context.Context, email, password string) (auth.Tokens, error) {
	return provider.asTokens(provider.provider.signIn(ctx, auth.APISession, email, password))
}

func (provider TokenProvider[User]) ChangePassword(ctx context.Context, session auth.Session, current, replacement string) (auth.Tokens, error) {
	session.Kind = auth.APISession
	return provider.asTokens(provider.provider.changePassword(ctx, session, current, replacement))
}

func (provider TokenProvider[User]) ChangeEmail(ctx context.Context, session auth.Session, password, email string) (auth.Tokens, error) {
	session.Kind = auth.APISession
	return provider.asTokens(provider.provider.changeEmail(ctx, session, password, email))
}

func (provider TokenProvider[User]) Refresh(ctx context.Context, refreshToken string) (auth.Tokens, error) {
	session, err := provider.rotate(ctx, refreshToken)
	if err != nil {
		return auth.Tokens{}, err
	}
	_, err = provider.provider.stores.Accounts.FindByID(ctx, session.UserID)
	if !errors.Is(err, models.ErrNotFound) {
		return provider.asTokens(session, err)
	}
	if err := provider.provider.stores.Sessions.InvalidateFamily(ctx, session.FamilyID); err != nil {
		return auth.Tokens{}, err
	}
	return auth.Tokens{}, auth.ErrInvalidRefresh
}

func (provider TokenProvider[User]) SignOut(ctx context.Context, session auth.Session, refreshToken string) error {
	families := map[string]bool{}
	if session.FamilyID != "" {
		families[session.FamilyID] = true
	}
	if refreshToken != "" {
		rotated, err := provider.rotate(ctx, refreshToken)
		if err != nil && !errors.Is(err, auth.ErrInvalidRefresh) {
			return err
		}
		if err == nil {
			families[rotated.FamilyID] = true
		}
	}
	for family := range families {
		if err := provider.provider.stores.Sessions.InvalidateFamily(ctx, family); err != nil {
			return err
		}
	}
	return nil
}

func (provider TokenProvider[User]) PublicKeys() (json.RawMessage, error) {
	return provider.keys.Public()
}

func (provider TokenProvider[User]) rotate(ctx context.Context, refreshToken string) (auth.Session, error) {
	session, err := provider.provider.stores.Sessions.Rotate(ctx, refreshToken, time.Now().Add(provider.provider.settings.SessionLifetime))
	if errors.Is(err, models.ErrNotFound) {
		return auth.Session{}, auth.ErrInvalidRefresh
	}
	if errors.Is(err, auth.ErrReusedToken) {
		return auth.Session{}, fmt.Errorf("%w: %w", auth.ErrInvalidRefresh, err)
	}
	return session, err
}

func (provider TokenProvider[User]) checkSession(ctx context.Context, claimed auth.Session) error {
	session, err := provider.provider.stores.Sessions.Find(ctx, claimed.ID)
	if err != nil {
		return err
	}
	if session.Kind != auth.APISession || session.UserID != claimed.UserID || session.FamilyID != claimed.FamilyID || !session.IsActive(time.Now()) {
		return models.ErrNotFound
	}
	return nil
}

func (provider TokenProvider[User]) asTokens(session auth.Session, err error) (auth.Tokens, error) {
	if err != nil {
		return auth.Tokens{}, err
	}
	access, lifetime, err := provider.keys.Issue(session)
	if err != nil {
		return auth.Tokens{}, err
	}
	return auth.Tokens{AccessToken: access, RefreshToken: session.RefreshToken, TokenType: "Bearer", ExpiresIn: int(lifetime.Seconds())}, nil
}
