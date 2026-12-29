package clerktest

import (
	"crypto/rsa"
	"net/http"
	"sync"
	"time"
)

type Clerk struct {
	mutex     sync.Mutex
	keys      []signingKey
	users     map[string]account
	keyReads  int
	intercept func(path string) error
}

type Token struct {
	UserID    string
	SessionID string
	Issuer    string
	Party     string
	Status    string
	Category  string
	Type      string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

type Webhook struct {
	Header http.Header
	Body   []byte
}

type signingKey struct {
	id     string
	secret *rsa.PrivateKey
}

type account struct {
	emails    []emailAddress
	primary   string
	updatedAt int64
}

type emailAddress struct {
	ID           string       `json:"id"`
	EmailAddress string       `json:"email_address"`
	Verification verification `json:"verification"`
}

type verification struct {
	Status string `json:"status"`
}

type claims struct {
	SessionID string `json:"sid,omitempty"`
	Party     string `json:"azp,omitempty"`
	Status    string `json:"sts,omitempty"`
	Version   int    `json:"v"`
}
