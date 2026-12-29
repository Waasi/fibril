package accounts

import (
	"context"
	"errors"

	"github.com/waasi/fibril/pkgs/data"
)

func (accounts ClerkAccounts[User, Pointer]) IDOf(user User) data.ID {
	return Pointer(&user).Base().ID
}

func (accounts ClerkAccounts[User, Pointer]) FindByClerkID(ctx context.Context, clerkID string) (User, error) {
	return accounts.users.FindOne(ctx, data.Where(data.Equal(clerkIDField, clerkID)))
}

func (accounts ClerkAccounts[User, Pointer]) SaveClerkUser(ctx context.Context, clerkID, email string) (User, error) {
	accounts.creation.Lock()
	defer accounts.creation.Unlock()
	user, err := accounts.FindByClerkID(ctx, clerkID)
	if errors.Is(err, data.ErrNotFound) {
		created := accounts.newUser()
		Pointer(&created).SetClerkUser(clerkID)
		Pointer(&created).SetSignInEmail(email)
		if created, err = accounts.users.Create(ctx, created); !errors.Is(err, data.ErrDuplicate) {
			return created, err
		}
		user, err = accounts.createdElsewhere(ctx, clerkID, err)
	}
	if err != nil || Pointer(&user).SignInEmail() == email {
		return user, err
	}
	Pointer(&user).SetSignInEmail(email)
	return accounts.users.UpdateByID(ctx, accounts.IDOf(user), user)
}

func (accounts ClerkAccounts[User, Pointer]) DeleteByClerkID(ctx context.Context, clerkID string) error {
	user, err := accounts.FindByClerkID(ctx, clerkID)
	if err != nil {
		return err
	}
	return accounts.users.DeleteByID(ctx, accounts.IDOf(user))
}

func (accounts ClerkAccounts[User, Pointer]) createdElsewhere(ctx context.Context, clerkID string, duplicate error) (User, error) {
	user, err := accounts.FindByClerkID(ctx, clerkID)
	if errors.Is(err, data.ErrNotFound) {
		return user, duplicate
	}
	return user, err
}
