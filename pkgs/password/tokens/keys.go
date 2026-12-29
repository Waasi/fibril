package tokens

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"

	"github.com/go-jose/go-jose/v4"
)

func parseKey(text, id string) (jose.JSONWebKey, error) {
	key, err := decodeKey(strings.TrimSpace(strings.ReplaceAll(text, `\n`, "\n")))
	if err != nil {
		return jose.JSONWebKey{}, err
	}
	parsed := jose.JSONWebKey{Key: key, KeyID: id, Use: signatureUse}
	switch key := key.(type) {
	case []byte:
		parsed.Algorithm = string(jose.HS256)
	case ed25519.PrivateKey, ed25519.PublicKey:
		parsed.Algorithm = string(jose.EdDSA)
	case *rsa.PrivateKey:
		parsed.Algorithm, err = rsaAlgorithm(&key.PublicKey)
	case *rsa.PublicKey:
		parsed.Algorithm, err = rsaAlgorithm(key)
	default:
		err = fmt.Errorf("a %T can't sign access tokens", key)
	}
	if err != nil || id != "" {
		return parsed, err
	}
	parsed.KeyID, err = fingerprint(parsed)
	return parsed, err
}

func fingerprint(key jose.JSONWebKey) (string, error) {
	if secret, isSecret := key.Key.([]byte); isSecret {
		digest := sha256.Sum256(secret)
		return base64.RawURLEncoding.EncodeToString(digest[:keyIDLength]), nil
	}
	digest, err := key.Thumbprint(crypto.SHA256)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(digest[:keyIDLength]), nil
}

func decodeKey(text string) (any, error) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return decodeSecret(text)
	}
	switch block.Type {
	case privateKeyBlock:
		return x509.ParsePKCS8PrivateKey(block.Bytes)
	case rsaPrivateKeyBlock:
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	case publicKeyBlock:
		return x509.ParsePKIXPublicKey(block.Bytes)
	}
	return nil, fmt.Errorf("a %s is not a key for access tokens", block.Type)
}

func decodeSecret(text string) ([]byte, error) {
	secret, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, errors.New("it is neither a PEM block nor base64")
	}
	if len(secret) < shortestSecret {
		return nil, fmt.Errorf("a secret needs at least %d bytes", shortestSecret)
	}
	return secret, nil
}

func rsaAlgorithm(key *rsa.PublicKey) (string, error) {
	if key.N.BitLen() < shortestRSAKey {
		return "", fmt.Errorf("an RSA key needs at least %d bits", shortestRSAKey)
	}
	return string(jose.RS256), nil
}

func canSign(key jose.JSONWebKey) bool {
	return key.Algorithm == string(jose.HS256) || !key.IsPublic()
}

func verifying(key jose.JSONWebKey) jose.JSONWebKey {
	if key.Algorithm == string(jose.HS256) {
		return key
	}
	return key.Public()
}
