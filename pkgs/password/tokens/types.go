package tokens

import (
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

type Settings struct {
	Algorithm     string
	Key           string
	KeyID         string
	PreviousKey   string
	PreviousKeyID string
	Issuer        string
	Lifetime      time.Duration
}

type InvalidSetting struct {
	Name string
	Err  error
}

type Keys struct {
	issuer     string
	lifetime   time.Duration
	signer     jose.Signer
	accepted   []jose.JSONWebKey
	algorithms []jose.SignatureAlgorithm
}

type claims struct {
	jwt.Claims
	FamilyID string `json:"sid"`
}
