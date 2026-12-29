package tokens

import "time"

const (
	HS256 = "hs256"
	EdDSA = "eddsa"
	RS256 = "rs256"

	DefaultLifetime = 15 * time.Minute

	longestLifetime    = 24 * time.Hour
	shortestSecret     = 32
	shortestRSAKey     = 2048
	keyIDLength        = 16
	clockDifference    = 5 * time.Second
	signatureUse       = "sig"
	privateKeyBlock    = "PRIVATE KEY"
	rsaPrivateKeyBlock = "RSA PRIVATE KEY"
	publicKeyBlock     = "PUBLIC KEY"
)
