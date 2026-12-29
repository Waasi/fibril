package clerktest

import (
	"time"

	"github.com/clerk/clerk-sdk-go/v2/jwt"
)

func New() *Clerk {
	return &Clerk{users: map[string]account{}, keys: []signingKey{{id: FirstKey, secret: sharedKey()}}}
}

func NewToken(userID string) Token {
	now := time.Now()
	return Token{
		UserID:    userID,
		SessionID: "sess_" + userID,
		Issuer:    Issuer,
		Party:     Party,
		Category:  jwt.SessionTokenCategory,
		IssuedAt:  now,
		ExpiresAt: now.Add(time.Minute),
	}
}
