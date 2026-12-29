package tokens

import "github.com/go-jose/go-jose/v4"

var (
	algorithms = map[string]jose.SignatureAlgorithm{HS256: jose.HS256, EdDSA: jose.EdDSA, RS256: jose.RS256}
	commands   = map[string]string{
		HS256: "openssl rand -base64 32",
		EdDSA: "openssl genpkey -algorithm ed25519",
		RS256: "openssl genpkey -algorithm rsa -pkeyopt rsa_keygen_bits:3072",
	}
)
