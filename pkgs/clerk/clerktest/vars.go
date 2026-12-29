package clerktest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"sync"
)

var (
	PublishableKey = "pk_test_" + base64.StdEncoding.EncodeToString([]byte("clerk.example.test$"))

	sharedKey = sync.OnceValue(func() *rsa.PrivateKey {
		secret, err := rsa.GenerateKey(rand.Reader, keyBits)
		if err != nil {
			panic(err)
		}
		return secret
	})
)
