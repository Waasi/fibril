package accounts

import (
	"context"
	"errors"

	"github.com/waasi/fibril/pkgs/data"
)

func (accounts Accounts[User, Pointer]) IDOf(user User) data.ID {
	return Pointer(&user).Base().ID
}

func (accounts Accounts[User, Pointer]) EmailOf(user User) string {
	return Pointer(&user).SignInEmail()
}

func (accounts Accounts[User, Pointer]) FindByID(ctx context.Context, id data.ID) (User, error) {
	return accounts.users.FindByID(ctx, id)
}

func (accounts Accounts[User, Pointer]) FindByEmail(ctx context.Context, email string) (User, error) {
	return accounts.users.FindOne(ctx, data.Where(data.Equal(emailField, email)))
}

func (accounts Accounts[User, Pointer]) Create(ctx context.Context, email string) (User, error) {
	user := accounts.newUser()
	Pointer(&user).SetSignInEmail(email)
	return accounts.claim(ctx, email, func() (User, error) { return accounts.users.Create(ctx, user) })
}

func (accounts Accounts[User, Pointer]) ChangeEmail(ctx context.Context, user User, email string) (User, error) {
	Pointer(&user).SetSignInEmail(email)
	return accounts.claim(ctx, email, func() (User, error) { return accounts.users.UpdateByID(ctx, accounts.IDOf(user), user) })
}

func (accounts Accounts[User, Pointer]) Delete(ctx context.Context, id data.ID) error {
	return accounts.users.DeleteByID(ctx, id)
}

func (accounts Accounts[User, Pointer]) claim(ctx context.Context, email string, save func() (User, error)) (User, error) {
	accounts.creation.Lock()
	defer accounts.creation.Unlock()
	var nobody User
	if _, err := accounts.FindByEmail(ctx, email); err == nil {
		return nobody, data.ErrDuplicate
	} else if !errors.Is(err, data.ErrNotFound) {
		return nobody, err
	}
	return save()
}
