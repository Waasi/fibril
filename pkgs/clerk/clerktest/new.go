package clerktest

import (
	"testing"
	"time"
)

func New(t testing.TB) *Clerk {
	t.Helper()
	secret, err := sharedKey()
	if err != nil {
		t.Fatal(err)
	}
	return &Clerk{users: map[string]account{}, keys: []signingKey{{id: FirstKey, secret: secret}}}
}

func NewToken(userID string) Token {
	now := time.Now()
	return Token{
		UserID:    userID,
		SessionID: "sess_" + userID,
		Issuer:    Issuer,
		Party:     Party,
		IssuedAt:  now,
		ExpiresAt: now.Add(time.Minute),
	}
}
