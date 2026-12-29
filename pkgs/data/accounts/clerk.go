package accounts

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/data"
)

func (accounts ClerkAccounts[User, Pointer]) IDOf(user User) data.ID {
	return Pointer(&user).Base().ID
}

func (accounts ClerkAccounts[User, Pointer]) FindByClerkID(ctx context.Context, clerkID string) (User, error) {
	return accounts.users.FindOne(ctx, data.Where(data.Equal(clerkIDField, clerkID)))
}

func (accounts ClerkAccounts[User, Pointer]) SaveClerkUser(ctx context.Context, clerkID, verifiedEmail string) (User, error) {
	accounts.creation.Lock()
	defer accounts.creation.Unlock()
	email := strings.ToLower(strings.TrimSpace(verifiedEmail))
	user, err := accounts.FindByClerkID(ctx, clerkID)
	if errors.Is(err, data.ErrNotFound) {
		return accounts.addClerkUser(ctx, clerkID, email)
	}
	if err != nil {
		return user, err
	}
	return accounts.updateEmail(ctx, user, email)
}

func (accounts ClerkAccounts[User, Pointer]) addClerkUser(ctx context.Context, clerkID, email string) (User, error) {
	unlinked, err := accounts.withoutClerkUser(ctx, email)
	if err != nil {
		var nobody User
		return nobody, err
	}
	added, err := accounts.linkOrCreate(ctx, unlinked, clerkID, email)
	if !errors.Is(err, data.ErrDuplicate) {
		return added, err
	}
	user, err := accounts.createdElsewhere(ctx, clerkID, err)
	if err != nil {
		return user, err
	}
	return accounts.updateEmail(ctx, user, email)
}

func (accounts ClerkAccounts[User, Pointer]) linkOrCreate(ctx context.Context, unlinked []User, clerkID, email string) (User, error) {
	if len(unlinked) == 1 {
		account := unlinked[0]
		Pointer(&account).SetClerkUser(clerkID)
		return accounts.users.UpdateByID(ctx, accounts.IDOf(account), account)
	}
	created := accounts.newUser()
	Pointer(&created).SetClerkUser(clerkID)
	Pointer(&created).SetSignInEmail(email)
	return accounts.users.Create(ctx, created)
}

func (accounts ClerkAccounts[User, Pointer]) updateEmail(ctx context.Context, user User, email string) (User, error) {
	if Pointer(&user).SignInEmail() == email {
		return user, nil
	}
	unlinked, err := accounts.withoutClerkUser(ctx, email)
	if err != nil {
		return user, err
	}
	for _, account := range unlinked {
		slog.Warn("a Clerk user verified the email of an account that stays separate, because they already have another one", "account", accounts.IDOf(account), "user", accounts.IDOf(user))
	}
	Pointer(&user).SetSignInEmail(email)
	return accounts.users.UpdateByID(ctx, accounts.IDOf(user), user)
}

func (accounts ClerkAccounts[User, Pointer]) withoutClerkUser(ctx context.Context, email string) ([]User, error) {
	if email == "" {
		return nil, nil
	}
	found, err := accounts.users.Find(ctx, data.Where(data.Equal(emailField, email)))
	return slices.DeleteFunc(found.Items, func(user User) bool { return Pointer(&user).ClerkUser() != "" }), err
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
