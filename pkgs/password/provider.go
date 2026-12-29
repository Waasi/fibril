package password

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (provider Provider[User]) SignUp(ctx context.Context, email, password string) (auth.Cookie, error) {
	return provider.asCookie(provider.signUp(ctx, auth.PageSession, email, password))
}

func (provider Provider[User]) SignIn(ctx context.Context, email, password string) (auth.Cookie, error) {
	return provider.asCookie(provider.signIn(ctx, auth.PageSession, email, password))
}

func (provider Provider[User]) ChangePassword(ctx context.Context, session auth.Session, current, replacement string) (auth.Cookie, error) {
	session.Kind = auth.PageSession
	return provider.asCookie(provider.changePassword(ctx, session, current, replacement))
}

func (provider Provider[User]) ChangeEmail(ctx context.Context, session auth.Session, password, email string) (auth.Cookie, error) {
	session.Kind = auth.PageSession
	return provider.asCookie(provider.changeEmail(ctx, session, password, email))
}

func (provider Provider[User]) signUp(ctx context.Context, kind auth.Kind, email, password string) (auth.Session, error) {
	email, emailErr := checkedEmail(email)
	if err := errors.Join(emailErr, provider.settings.checkPassword(password)); err != nil {
		return auth.Session{}, err
	}
	hash, err := provider.hasher.Hash(ctx, password)
	if err != nil {
		return auth.Session{}, err
	}
	user, err := provider.stores.Accounts.Create(ctx, email)
	if errors.Is(err, models.ErrDuplicate) {
		return auth.Session{}, auth.ErrEmailTaken
	}
	if err != nil {
		return auth.Session{}, err
	}
	id := provider.stores.Accounts.IDOf(user)
	if err := provider.stores.Passwords.Save(ctx, id, hash); err != nil {
		return auth.Session{}, errors.Join(err, provider.undoSignUp(ctx, id))
	}
	return provider.start(ctx, id, kind, hash, password)
}

func (provider Provider[User]) undoSignUp(ctx context.Context, userID models.ID) error {
	return insist(ctx, func(ctx context.Context) error {
		if err := provider.stores.Accounts.Delete(ctx, userID); !errors.Is(err, models.ErrNotFound) {
			return err
		}
		return nil
	})
}

func (provider Provider[User]) signIn(ctx context.Context, kind auth.Kind, email, password string) (auth.Session, error) {
	id, hash, err := provider.findPassword(ctx, email)
	if errors.Is(err, models.ErrNotFound) {
		hash = provider.decoy
	} else if err != nil {
		return auth.Session{}, err
	}
	isRight, verifyErr := provider.hasher.Verify(ctx, hash, truncated(password))
	if verifyErr != nil {
		return auth.Session{}, verifyErr
	}
	if err != nil || !isRight {
		return auth.Session{}, auth.ErrWrongCredentials
	}
	if provider.hasher.canImprove(hash, password) {
		if err := provider.rehash(ctx, id, hash, password); err != nil {
			return auth.Session{}, err
		}
	}
	return provider.start(ctx, id, kind, hash, password)
}

func (provider Provider[User]) RequestReset(ctx context.Context, email string, deliver func(ctx context.Context, reset auth.Reset) error) error {
	email, err := checkedEmail(email)
	if err != nil {
		return err
	}
	user, err := provider.stores.Accounts.FindByEmail(ctx, email)
	if errors.Is(err, models.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	token, err := provider.stores.ResetTokens.Create(ctx, auth.ResetToken{
		UserID:    provider.stores.Accounts.IDOf(user),
		Email:     email,
		ExpiresAt: time.Now().Add(provider.settings.ResetLifetime),
	})
	if err != nil {
		return err
	}
	link := strings.TrimSuffix(provider.settings.Address, "/") + provider.settings.ResetPath + "?" + url.Values{TokenParameter: {token}}.Encode()
	return deliver(ctx, auth.Reset{Email: email, Link: link})
}

func (provider Provider[User]) ResetPassword(ctx context.Context, token, password string) error {
	if err := provider.settings.checkPassword(password); err != nil {
		return err
	}
	hash, err := provider.hasher.Hash(ctx, password)
	if err != nil {
		return err
	}
	reset, err := provider.stores.ResetTokens.Consume(ctx, token)
	if errors.Is(err, models.ErrNotFound) {
		return auth.ErrInvalidReset
	}
	if err != nil {
		return err
	}
	user, err := provider.stores.Accounts.FindByID(ctx, reset.UserID)
	if errors.Is(err, models.ErrNotFound) || (err == nil && NormalizeEmail(provider.stores.Accounts.EmailOf(user)) != reset.Email) {
		return auth.ErrInvalidReset
	}
	if err != nil {
		return err
	}
	return provider.signOutEverywhere(ctx, reset.UserID, func() error { return provider.stores.Passwords.Save(ctx, reset.UserID, hash) })
}

func (provider Provider[User]) changePassword(ctx context.Context, session auth.Session, current, replacement string) (auth.Session, error) {
	if err := provider.settings.checkPassword(replacement); err != nil {
		return auth.Session{}, err
	}
	stored, err := provider.checkCurrent(ctx, session.UserID, current)
	if err != nil {
		return auth.Session{}, err
	}
	hash, err := provider.hasher.Hash(ctx, replacement)
	if err != nil {
		return auth.Session{}, err
	}
	err = provider.signOutEverywhere(ctx, session.UserID, func() error {
		return provider.stores.Passwords.Replace(ctx, session.UserID, stored, hash)
	})
	if errors.Is(err, models.ErrNotFound) {
		return auth.Session{}, auth.ErrWrongPassword
	}
	if err != nil {
		return auth.Session{}, err
	}
	renewed, err := provider.start(ctx, session.UserID, session.Kind, hash, replacement)
	return renewed, asWrongPassword(err)
}

func (provider Provider[User]) changeEmail(ctx context.Context, session auth.Session, password, email string) (auth.Session, error) {
	email, err := checkedEmail(email)
	if err != nil {
		return auth.Session{}, err
	}
	stored, err := provider.checkCurrent(ctx, session.UserID, password)
	if err != nil {
		return auth.Session{}, err
	}
	user, err := provider.stores.Accounts.FindByID(ctx, session.UserID)
	if err != nil {
		return auth.Session{}, err
	}
	previous := provider.stores.Accounts.EmailOf(user)
	moved, err := provider.moveAccount(ctx, user, email, stored, password)
	if err != nil {
		return auth.Session{}, asWrongPassword(err)
	}
	renewed, err := provider.start(ctx, session.UserID, session.Kind, stored, password)
	if errors.Is(err, auth.ErrWrongCredentials) {
		err = errors.Join(auth.ErrWrongPassword, insist(ctx, func(ctx context.Context) error {
			_, err := provider.setEmail(ctx, moved, previous)
			return err
		}))
	}
	return renewed, err
}

func (provider Provider[User]) moveAccount(ctx context.Context, user User, email, hash, password string) (User, error) {
	id := provider.stores.Accounts.IDOf(user)
	if err := provider.confirm(ctx, id, hash, password); err != nil {
		return user, err
	}
	moved, err := provider.setEmail(ctx, user, email)
	if errors.Is(err, models.ErrDuplicate) {
		return user, auth.ErrEmailTaken
	}
	if err != nil {
		return user, err
	}
	return moved, provider.endSessions(ctx, id)
}

func (provider Provider[User]) setEmail(ctx context.Context, user User, email string) (User, error) {
	if NormalizeEmail(provider.stores.Accounts.EmailOf(user)) == NormalizeEmail(email) {
		return user, nil
	}
	return provider.stores.Accounts.ChangeEmail(ctx, user, email)
}

func (provider Provider[User]) findPassword(ctx context.Context, email string) (models.ID, string, error) {
	user, err := provider.stores.Accounts.FindByEmail(ctx, NormalizeEmail(email))
	if err != nil {
		return "", "", err
	}
	id := provider.stores.Accounts.IDOf(user)
	hash, err := provider.stores.Passwords.Find(ctx, id)
	return id, hash, err
}

func (provider Provider[User]) checkCurrent(ctx context.Context, userID models.ID, password string) (string, error) {
	stored, err := provider.stores.Passwords.Find(ctx, userID)
	if errors.Is(err, models.ErrNotFound) {
		return "", auth.ErrWrongPassword
	}
	if err != nil {
		return "", err
	}
	isRight, err := provider.hasher.Verify(ctx, stored, truncated(password))
	if err == nil && !isRight {
		return "", auth.ErrWrongPassword
	}
	return stored, err
}

func (provider Provider[User]) rehash(ctx context.Context, userID models.ID, hash, password string) error {
	improved, err := provider.hasher.Hash(ctx, password)
	if err != nil {
		return err
	}
	if err := provider.stores.Passwords.Replace(ctx, userID, hash, improved); err != nil && !errors.Is(err, models.ErrNotFound) {
		return err
	}
	return nil
}

func asWrongPassword(err error) error {
	if errors.Is(err, auth.ErrWrongCredentials) {
		return auth.ErrWrongPassword
	}
	return err
}

func truncated(password string) string {
	return password[:min(len(password), maximumLength*utf8.UTFMax+1)]
}
