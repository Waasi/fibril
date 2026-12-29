package datatest

import (
	"context"
	"time"

	"github.com/waasi/fibril/pkgs/models/auth"
)

func (everyone SignedIn[User]) Authenticate(ctx context.Context, _ auth.Credentials) (auth.Identity[User], error) {
	if err := ctx.Err(); err != nil {
		return auth.Identity[User]{}, err
	}
	now := time.Now()
	session := auth.Session{ID: "test", FamilyID: "test", UserID: everyone.ID, Kind: auth.PageSession, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	return auth.Identity[User]{User: everyone.User, Session: session}, nil
}
