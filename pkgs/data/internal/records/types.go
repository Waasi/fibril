package records

import (
	"context"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/models/auth"
)

type Password struct {
	UserID data.ID `bson:"_id"`
	Hash   string  `bson:"hash"`
}

type ResetToken struct {
	Selector  string    `bson:"_id"`
	Digest    string    `bson:"digest"`
	UserID    data.ID   `bson:"userId"`
	Email     string    `bson:"email"`
	ExpiresAt time.Time `bson:"expiresAt"`
}

type Session struct {
	Digest        string    `bson:"_id"`
	FamilyID      string    `bson:"familyId"`
	UserID        data.ID   `bson:"userId"`
	Kind          auth.Kind `bson:"kind"`
	CreatedAt     time.Time `bson:"createdAt"`
	ExpiresAt     time.Time `bson:"expiresAt"`
	InvalidatedAt time.Time `bson:"invalidatedAt,omitempty"`
	Refresh       string    `bson:"refresh,omitempty"`
	Replacement   string    `bson:"replacement,omitempty"`
}

type Rotations interface {
	Create(ctx context.Context, session auth.Session) (auth.Session, error)
	Invalidate(ctx context.Context, id string) error
	InvalidateFamily(ctx context.Context, familyID string) error
	Record(ctx context.Context, id string) (Session, error)
	Replace(ctx context.Context, id, replacement string) error
}
