package clerktest

import (
	"crypto/rand"
	"crypto/rsa"
	"sync"
)

var sharedKey = sync.OnceValues(func() (*rsa.PrivateKey, error) { return rsa.GenerateKey(rand.Reader, keyBits) })
