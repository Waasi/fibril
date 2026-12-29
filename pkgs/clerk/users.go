package clerk

import (
	"cmp"
	"context"
	"errors"
	"net/http"

	sdk "github.com/clerk/clerk-sdk-go/v2"

	"github.com/waasi/fibril/pkgs/models"
)

func (provider Provider[User]) sync(ctx context.Context, clerkID string) (User, error) {
	var nobody User
	current, err := provider.fetch(ctx, clerkID)
	if err != nil {
		return nobody, err
	}
	for range saveAttempts {
		saved, err := provider.accounts.SaveClerkUser(ctx, clerkID, emailOf(current))
		if err != nil {
			return nobody, err
		}
		latest, err := provider.fetch(ctx, clerkID)
		if errors.Is(err, models.ErrNotFound) {
			return nobody, cmp.Or(provider.remove(ctx, clerkID), err)
		}
		if err != nil {
			return nobody, err
		}
		if latest.UpdatedAt == current.UpdatedAt {
			return saved, nil
		}
		current = latest
	}
	return nobody, ErrUnsettled
}

func (provider Provider[User]) fetch(ctx context.Context, clerkID string) (*sdk.User, error) {
	found, err := provider.users.Get(ctx, clerkID)
	var refused *sdk.APIErrorResponse
	if errors.As(err, &refused) && refused.HTTPStatusCode == http.StatusNotFound {
		return nil, models.ErrNotFound
	}
	return found, err
}

func (provider Provider[User]) remove(ctx context.Context, clerkID string) error {
	if err := provider.accounts.DeleteByClerkID(ctx, clerkID); err != nil && !errors.Is(err, models.ErrNotFound) {
		return err
	}
	return nil
}

func emailOf(user *sdk.User) string {
	if user.PrimaryEmailAddressID == nil {
		return ""
	}
	for _, address := range user.EmailAddresses {
		if address.ID == *user.PrimaryEmailAddressID && address.Verification != nil && address.Verification.Status == verifiedEmail {
			return address.EmailAddress
		}
	}
	return ""
}
