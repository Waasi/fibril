package clerktest

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/waasi/fibril/pkgs/clerk"
)

func (fake *Clerk) Settings() clerk.Settings {
	return clerk.Settings{
		Issuer:            Issuer,
		SecretKey:         apiKey,
		PublishableKey:    PublishableKey,
		WebhookSecret:     WebhookSecret,
		AuthorizedParties: []string{Party},
		ReadsCookie:       true,
		Client:            &http.Client{Transport: fake},
	}
}

func (fake *Clerk) AddKey(t testing.TB, id string, bits int) {
	t.Helper()
	secret, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.keys = append(fake.keys, signingKey{id: id, secret: secret})
}

func (fake *Clerk) RemoveFirstKey() {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.keys = fake.keys[1:]
}

func (fake *Clerk) KeyReads() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.keyReads
}

func (fake *Clerk) SaveUser(id, email string) {
	fake.saveUser(id, email, "verified")
}

func (fake *Clerk) SaveUnverifiedUser(id, email string) {
	fake.saveUser(id, email, "unverified")
}

func (fake *Clerk) DeleteUser(id string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	delete(fake.users, id)
}

func (fake *Clerk) Intercept(before func(path string) error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.intercept = before
}

func (fake *Clerk) Sign(t testing.TB, token Token) string {
	t.Helper()
	fake.mutex.Lock()
	key := fake.keys[len(fake.keys)-1]
	fake.mutex.Unlock()
	options := (&jose.SignerOptions{}).WithHeader("kid", key.id).WithType(jose.ContentType(token.Type))
	if token.Type == "" {
		options.WithType("JWT")
	}
	if token.Category != "" {
		options.WithHeader("cat", token.Category)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key.secret}, options)
	if err != nil {
		t.Fatal(err)
	}
	standard := jwt.Claims{Subject: token.UserID, Issuer: token.Issuer}
	if !token.IssuedAt.IsZero() {
		standard.IssuedAt = jwt.NewNumericDate(token.IssuedAt)
	}
	if !token.ExpiresAt.IsZero() {
		standard.Expiry = jwt.NewNumericDate(token.ExpiresAt)
	}
	signed, err := jwt.Signed(signer).Claims(standard).Claims(claims{SessionID: token.SessionID, Party: token.Party, Status: token.Status, Version: 2}).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func (fake *Clerk) Event(t testing.TB, name, userID string) Webhook {
	t.Helper()
	body, err := json.Marshal(map[string]any{"type": name, "object": "event", "data": map[string]any{"id": userID}})
	if err != nil {
		t.Fatal(err)
	}
	return SignEvent(t, WebhookSecret, time.Now(), body)
}

func SignEvent(t testing.TB, secret string, sentAt time.Time, body []byte) Webhook {
	t.Helper()
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		t.Fatal(err)
	}
	id, timestamp := "msg_"+rand.Text(), strconv.FormatInt(sentAt.Unix(), 10)
	signer := hmac.New(sha256.New, key)
	_, _ = signer.Write([]byte(id + "." + timestamp + "." + string(body)))
	header := http.Header{}
	header.Set("Content-Type", "application/json")
	header.Set("Svix-Id", id)
	header.Set("Svix-Timestamp", timestamp)
	header.Set("Svix-Signature", "v1,"+base64.StdEncoding.EncodeToString(signer.Sum(nil)))
	return Webhook{Header: header, Body: body}
}

func (fake *Clerk) RoundTrip(request *http.Request) (*http.Response, error) {
	fake.mutex.Lock()
	intercept := fake.intercept
	if request.URL.Path == keysPath {
		fake.keyReads++
	}
	fake.mutex.Unlock()
	status, answer := fake.answer(request)
	if intercept != nil {
		if err := intercept(request.URL.Path); err != nil {
			return nil, err
		}
	}
	if err := request.Context().Err(); err != nil {
		return nil, err
	}
	body, err := json.Marshal(answer)
	if err != nil {
		return nil, err
	}
	recorder := httptest.NewRecorder()
	recorder.Header().Set("Content-Type", "application/json")
	recorder.WriteHeader(status)
	if _, err := recorder.Write(body); err != nil {
		return nil, err
	}
	return recorder.Result(), nil
}

func (fake *Clerk) answer(request *http.Request) (int, any) {
	if request.Header.Get("Authorization") != "Bearer "+apiKey {
		return http.StatusUnauthorized, refusal("authorization_invalid")
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if request.URL.Path == keysPath {
		var public jose.JSONWebKeySet
		for _, key := range fake.keys {
			public.Keys = append(public.Keys, jose.JSONWebKey{Key: key.secret.Public(), KeyID: key.id, Algorithm: string(jose.RS256), Use: "sig"})
		}
		return http.StatusOK, public
	}
	if request.URL.Path == strings.TrimSuffix(userPath, "/") {
		return http.StatusOK, []any{}
	}
	id, isUser := strings.CutPrefix(request.URL.Path, userPath)
	found, isKnown := fake.users[id]
	if !isUser || !isKnown {
		return http.StatusNotFound, refusal("resource_not_found")
	}
	return http.StatusOK, map[string]any{
		"id":                       id,
		"object":                   "user",
		"email_addresses":          found.emails,
		"primary_email_address_id": found.primary,
		"updated_at":               found.updatedAt,
	}
}

func (fake *Clerk) saveUser(id, email, status string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.users[id] = account{
		emails: []emailAddress{
			{ID: "idn_other", EmailAddress: "other." + email, Verification: verification{Status: "verified"}},
			{ID: "idn_primary", EmailAddress: email, Verification: verification{Status: status}},
		},
		primary:   "idn_primary",
		updatedAt: fake.users[id].updatedAt + 1,
	}
}

func refusal(code string) map[string]any {
	return map[string]any{"errors": []map[string]string{{"code": code, "message": code}}}
}
