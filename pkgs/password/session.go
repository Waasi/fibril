package password

import (
	"context"
	"errors"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (provider Provider[User]) Authenticate(ctx context.Context, credentials auth.Credentials) (auth.Identity[User], error) {
	id := credentials.Cookies[auth.SessionCookie]
	if id == "" {
		return auth.Identity[User]{}, models.ErrNotFound
	}
	session, err := provider.stores.Sessions.Find(ctx, id)
	if err != nil {
		return auth.Identity[User]{}, err
	}
	if session.Kind != auth.PageSession || !session.IsActive(time.Now()) {
		return auth.Identity[User]{}, models.ErrNotFound
	}
	user, err := provider.stores.Accounts.FindByID(ctx, session.UserID)
	if err != nil {
		return auth.Identity[User]{}, err
	}
	identity := auth.Identity[User]{User: user, Session: session}
	lifetime := provider.settings.SessionLifetime
	if time.Until(session.ExpiresAt) > lifetime-lifetime/renewals {
		return identity, nil
	}
	if identity.Session, err = provider.stores.Sessions.Extend(ctx, id, time.Now().Add(lifetime)); err != nil {
		return auth.Identity[User]{}, err
	}
	identity.Cookie = provider.cookieFor(identity.Session)
	return identity, nil
}

func (provider Provider[User]) SignOut(ctx context.Context, session auth.Session) (auth.Cookie, error) {
	if err := provider.stores.Sessions.Invalidate(ctx, session.ID); err != nil && !errors.Is(err, models.ErrNotFound) {
		return auth.Cookie{}, err
	}
	return auth.Cookie{IsSecure: provider.isSecure}, nil
}

func (provider Provider[User]) start(ctx context.Context, userID models.ID, kind auth.Kind, hash, password string) (auth.Session, error) {
	session, err := provider.stores.Sessions.Create(ctx, auth.Session{
		UserID:    userID,
		Kind:      kind,
		ExpiresAt: time.Now().Add(provider.settings.SessionLifetime),
	})
	if err != nil {
		return auth.Session{}, err
	}
	if err := provider.confirm(ctx, userID, hash, password); err != nil {
		return auth.Session{}, errors.Join(err, insist(ctx, func(ctx context.Context) error {
			_, err := provider.SignOut(ctx, session)
			return err
		}))
	}
	return session, nil
}

func (provider Provider[User]) confirm(ctx context.Context, userID models.ID, hash, password string) error {
	current, err := provider.stores.Passwords.Find(ctx, userID)
	if errors.Is(err, models.ErrNotFound) {
		return auth.ErrWrongCredentials
	}
	if err != nil || current == hash {
		return err
	}
	isRight, err := provider.hasher.Verify(ctx, current, password)
	if err == nil && !isRight {
		return auth.ErrWrongCredentials
	}
	return err
}

func (provider Provider[User]) signOutEverywhere(ctx context.Context, userID models.ID, change func() error) error {
	if err := provider.stores.Sessions.InvalidateUser(ctx, userID); err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	return provider.endSessions(ctx, userID)
}

func (provider Provider[User]) endSessions(ctx context.Context, userID models.ID) error {
	return errors.Join(
		insist(ctx, func(ctx context.Context) error { return provider.stores.Sessions.InvalidateUser(ctx, userID) }),
		insist(ctx, func(ctx context.Context) error { return provider.stores.ResetTokens.DeleteUser(ctx, userID) }),
	)
}

func (provider Provider[User]) asCookie(session auth.Session, err error) (auth.Cookie, error) {
	if err != nil {
		return auth.Cookie{}, err
	}
	return provider.cookieFor(session), nil
}

func (provider Provider[User]) cookieFor(session auth.Session) auth.Cookie {
	return auth.Cookie{Value: session.ID, ExpiresAt: session.ExpiresAt, IsSecure: provider.isSecure}
}

func insist(ctx context.Context, action func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	var err error
	for range attempts {
		if err = action(ctx); err == nil {
			return nil
		}
	}
	return err
}
