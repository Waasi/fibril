package datatest

import (
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/records"
)

func NewStore[T any, PT data.Model[T]]() Store[T, PT] {
	return Store[T, PT]{&contents{documents: map[data.ID]bson.Raw{}}}
}

func NewSessions() Sessions {
	return Sessions{&signedIn{records: map[string]records.Session{}}}
}

func NewPasswords() Passwords {
	return Passwords{&savedPasswords{records: map[data.ID]records.Password{}}}
}

func NewResetTokens() ResetTokens {
	return ResetTokens{&requestedResets{records: map[string]records.ResetToken{}}}
}
