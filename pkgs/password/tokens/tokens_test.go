package tokens_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
	"github.com/waasi/fibril/pkgs/password/tokens"
)

const (
	issuer = "https://example.com"
	member = "65a00000000000000000000a"
)

func newSecret() string {
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	return base64.StdEncoding.EncodeToString(secret)
}

func encode(t *testing.T, key crypto.Signer) (private, public string) {
	t.Helper()
	privateKey, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	return pemOf("PRIVATE KEY", privateKey), pemOf("PUBLIC KEY", publicKey)
}

func pemOf(kind string, content []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: content}))
}

func newEd25519(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func newRSA(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func open(t *testing.T, settings tokens.Settings) tokens.Keys {
	t.Helper()
	settings.Issuer = issuer
	keys, err := tokens.New(settings)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func session() auth.Session {
	return auth.Session{ID: "session", FamilyID: "family", UserID: member, Kind: auth.APISession, ExpiresAt: time.Now().Add(time.Hour)}
}

func issue(t *testing.T, keys tokens.Keys) string {
	t.Helper()
	token, _, err := keys.Issue(session())
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func claimsOf(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	content, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(content, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func TestEveryAlgorithmSignsTokensThatItAccepts(t *testing.T) {
	edwards, _ := encode(t, newEd25519(t))
	rivest := newRSA(t, 2048)
	large, _ := encode(t, newRSA(t, 3072))
	for name, settings := range map[string]tokens.Settings{
		"default":            {Key: newSecret()},
		"hs256":              {Algorithm: "hs256", Key: newSecret()},
		"eddsa":              {Algorithm: "eddsa", Key: edwards},
		"eddsa on one line":  {Algorithm: "eddsa", Key: strings.ReplaceAll(edwards, "\n", `\n`)},
		"rs256":              {Algorithm: "rs256", Key: pemOf("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(rivest))},
		"rs256 with a name":  {Algorithm: "rs256", Key: large, KeyID: "2027"},
		"hs256 for a minute": {Key: newSecret(), Lifetime: time.Minute},
	} {
		keys := open(t, settings)
		token, lifetime, err := keys.Issue(session())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		found, err := keys.Verify(token)
		if err != nil || found.ID != "session" || found.FamilyID != "family" || found.UserID != member || found.Kind != auth.APISession || !found.IsActive(time.Now()) {
			t.Errorf("%s: got %+v, %v", name, found, err)
		}
		want := 15 * time.Minute
		if settings.Lifetime != 0 {
			want = settings.Lifetime
		}
		if claims := claimsOf(t, token); lifetime != want || len(claims) != 6 || claims["iss"] != issuer || claims["exp"].(float64)-claims["iat"].(float64) != want.Seconds() {
			t.Errorf("%s: %s, %v", name, lifetime, claims)
		}
	}
}

func TestATokenNeverOutlivesItsSession(t *testing.T) {
	ending := session()
	ending.ExpiresAt = time.Now().Add(time.Minute)
	keys := open(t, tokens.Settings{Key: newSecret()})
	token, lifetime, err := keys.Issue(ending)
	if err != nil || lifetime > time.Minute || lifetime < 50*time.Second {
		t.Fatalf("got %s, %v", lifetime, err)
	}
	if found, err := keys.Verify(token); err != nil || found.ExpiresAt.After(ending.ExpiresAt) {
		t.Errorf("got %+v, %v", found, err)
	}
}

func TestTokensOfThePreviousKeyAreAccepted(t *testing.T) {
	edwards, edwardsPublic := encode(t, newEd25519(t))
	rivest, rivestPublic := encode(t, newRSA(t, 2048))
	secret, next := newSecret(), newSecret()
	for name, test := range map[string]struct{ before, after tokens.Settings }{
		"another secret":    {tokens.Settings{Key: secret}, tokens.Settings{Key: next, PreviousKey: secret}},
		"named keys":        {tokens.Settings{Key: secret, KeyID: "a"}, tokens.Settings{Key: next, KeyID: "b", PreviousKey: secret, PreviousKeyID: "a"}},
		"another algorithm": {tokens.Settings{Key: secret}, tokens.Settings{Algorithm: "eddsa", Key: edwards, PreviousKey: secret}},
		"a public key":      {tokens.Settings{Algorithm: "eddsa", Key: edwards}, tokens.Settings{Algorithm: "rs256", Key: rivest, PreviousKey: edwardsPublic}},
		"a private key":     {tokens.Settings{Algorithm: "rs256", Key: rivest}, tokens.Settings{Algorithm: "eddsa", Key: edwards, PreviousKey: rivest}},
		"an RSA public key": {tokens.Settings{Algorithm: "rs256", Key: rivest}, tokens.Settings{Key: secret, PreviousKey: rivestPublic}},
	} {
		before, after := open(t, test.before), open(t, test.after)
		old, current := issue(t, before), issue(t, after)
		if _, err := after.Verify(old); err != nil {
			t.Errorf("%s: the old token: %v", name, err)
		}
		if _, err := after.Verify(current); err != nil {
			t.Errorf("%s: the new token: %v", name, err)
		}
		if _, err := before.Verify(current); !errors.Is(err, tokens.ErrInvalidToken) {
			t.Errorf("%s: an unknown key was accepted: %v", name, err)
		}
		test.after.PreviousKey, test.after.PreviousKeyID = "", ""
		if _, err := open(t, test.after).Verify(old); !errors.Is(err, tokens.ErrInvalidToken) {
			t.Errorf("%s: a removed key was accepted: %v", name, err)
		}
	}
}

func TestForgedTokensAreRefused(t *testing.T) {
	secret := newSecret()
	raw, err := base64.StdEncoding.DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	private := newEd25519(t)
	edwards, edwardsPublic := encode(t, private)
	symmetric, asymmetric := open(t, tokens.Settings{Key: secret, KeyID: "key"}), open(t, tokens.Settings{Algorithm: "eddsa", Key: edwards, KeyID: "key"})
	now := time.Now()
	valid := func() map[string]any {
		return map[string]any{"iss": issuer, "sub": member, "jti": "session", "sid": "family", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix()}
	}
	sign := func(algorithm jose.SignatureAlgorithm, key any, id string, change func(claims map[string]any)) string {
		t.Helper()
		signer, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: key}, new(jose.SignerOptions).WithHeader("kid", id))
		if err != nil {
			t.Fatal(err)
		}
		claims := valid()
		change(claims)
		token, err := jwt.Signed(signer).Claims(claims).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	same := func(map[string]any) {}
	with := func(claim string, value any) func(map[string]any) {
		return func(claims map[string]any) { claims[claim] = value }
	}
	if _, err := symmetric.Verify(sign(jose.HS256, raw, "key", same)); err != nil {
		t.Fatalf("the unchanged token: %v", err)
	}
	unsigned := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","kid":"key"}`)) + "." + strings.Split(sign(jose.HS256, raw, "key", same), ".")[1] + "."
	for name, token := range map[string]string{
		"nothing":              "",
		"nonsense":             "a.b.c",
		"unsigned":             unsigned,
		"another secret":       sign(jose.HS256, []byte(strings.Repeat("x", 32)), "key", same),
		"another algorithm":    sign(jose.HS512, []byte(strings.Repeat("x", 64)), "key", same),
		"another key ID":       sign(jose.HS256, raw, "other", same),
		"no key ID":            sign(jose.HS256, raw, "", same),
		"another issuer":       sign(jose.HS256, raw, "key", with("iss", "https://elsewhere.example")),
		"no issuer":            sign(jose.HS256, raw, "key", with("iss", "")),
		"expired":              sign(jose.HS256, raw, "key", with("exp", now.Add(-time.Minute).Unix())),
		"no expiry":            sign(jose.HS256, raw, "key", with("exp", nil)),
		"issued in the future": sign(jose.HS256, raw, "key", with("iat", now.Add(time.Minute).Unix())),
		"no time of issue":     sign(jose.HS256, raw, "key", with("iat", nil)),
		"no user":              sign(jose.HS256, raw, "key", with("sub", "")),
		"no session":           sign(jose.HS256, raw, "key", with("jti", "")),
		"no family":            sign(jose.HS256, raw, "key", with("sid", "")),
	} {
		if found, err := symmetric.Verify(token); !errors.Is(err, tokens.ErrInvalidToken) || found != (auth.Session{}) {
			t.Errorf("%s: got %+v, %v", name, found, err)
		}
	}
	for name, token := range map[string]string{
		"the public key as a secret": sign(jose.HS256, []byte(edwardsPublic), "key", same),
		"the raw public key":         sign(jose.HS256, []byte(private.Public().(ed25519.PublicKey)), "key", same),
	} {
		if _, err := asymmetric.Verify(token); !errors.Is(err, tokens.ErrInvalidToken) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestOnlyPublicKeysAreShared(t *testing.T) {
	private := newEd25519(t)
	edwards, _ := encode(t, private)
	rivest, _ := encode(t, newRSA(t, 2048))
	if shared, err := open(t, tokens.Settings{Key: newSecret(), PreviousKey: newSecret()}).Public(); !errors.Is(err, models.ErrNotFound) || shared != nil {
		t.Errorf("secrets: got %s, %v", shared, err)
	}
	keys := open(t, tokens.Settings{Algorithm: "eddsa", Key: edwards, KeyID: "new", PreviousKey: rivest, PreviousKeyID: "old"})
	shared, err := keys.Public()
	if err != nil {
		t.Fatal(err)
	}
	var set struct{ Keys []map[string]string }
	if err := json.Unmarshal(shared, &set); err != nil || len(set.Keys) != 2 {
		t.Fatalf("got %s, %v", shared, err)
	}
	for index, want := range []map[string]string{{"kid": "new", "alg": "EdDSA", "kty": "OKP", "use": "sig"}, {"kid": "old", "alg": "RS256", "kty": "RSA", "use": "sig"}} {
		for name, value := range want {
			if set.Keys[index][name] != value {
				t.Errorf("%s: got %q, want %q", name, set.Keys[index][name], value)
			}
		}
		for _, secret := range []string{"d", "p", "q", "dp", "dq", "qi", "k"} {
			if _, isShared := set.Keys[index][secret]; isShared {
				t.Errorf("%s is shared", secret)
			}
		}
	}
	var read jose.JSONWebKeySet
	if err := json.Unmarshal(shared, &read); err != nil {
		t.Fatal(err)
	}
	parsed, err := jwt.ParseSigned(issue(t, keys), []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil {
		t.Fatal(err)
	}
	var claims jwt.Claims
	if err := parsed.Claims(read.Key("new")[0], &claims); err != nil || claims.ID != "session" {
		t.Errorf("another service can't check the token: %+v, %v", claims, err)
	}
	if secretToo, err := open(t, tokens.Settings{Algorithm: "eddsa", Key: edwards, PreviousKey: newSecret()}).Public(); err != nil || strings.Contains(string(secretToo), "oct") {
		t.Errorf("a previous secret is shared: %s, %v", secretToo, err)
	}
}

func TestSettingsAreChecked(t *testing.T) {
	secret := newSecret()
	edwards, edwardsPublic := encode(t, newEd25519(t))
	small, smallPublic := encode(t, newRSA(t, 1024))
	curve, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	elliptical, _ := encode(t, curve)
	for name, test := range map[string]struct {
		wrong    string
		settings tokens.Settings
	}{
		"no key":                    {"Key", tokens.Settings{}},
		"an unknown algorithm":      {"Algorithm", tokens.Settings{Algorithm: "none", Key: secret}},
		"a short secret":            {"Key", tokens.Settings{Key: base64.StdEncoding.EncodeToString([]byte("short"))}},
		"a password":                {"Key", tokens.Settings{Key: "correct horse battery staple, and then some"}},
		"a key for eddsa":           {"Key", tokens.Settings{Key: edwards}},
		"a secret for eddsa":        {"Key", tokens.Settings{Algorithm: "eddsa", Key: secret}},
		"a public key":              {"Key", tokens.Settings{Algorithm: "eddsa", Key: edwardsPublic}},
		"an eddsa key for rs256":    {"Key", tokens.Settings{Algorithm: "rs256", Key: edwards}},
		"a small RSA key":           {"Key", tokens.Settings{Algorithm: "rs256", Key: small}},
		"another kind of key":       {"Key", tokens.Settings{Algorithm: "eddsa", Key: elliptical}},
		"a certificate":             {"Key", tokens.Settings{Algorithm: "eddsa", Key: pemOf("CERTIFICATE", []byte("x"))}},
		"a broken key":              {"Key", tokens.Settings{Algorithm: "eddsa", Key: pemOf("PRIVATE KEY", []byte("x"))}},
		"a negative lifetime":       {"Lifetime", tokens.Settings{Key: secret, Lifetime: -1}},
		"a long lifetime":           {"Lifetime", tokens.Settings{Key: secret, Lifetime: 25 * time.Hour}},
		"a broken previous key":     {"PreviousKey", tokens.Settings{Key: secret, PreviousKey: "?"}},
		"a small previous key":      {"PreviousKey", tokens.Settings{Key: secret, PreviousKey: smallPublic}},
		"the same key twice":        {"PreviousKey", tokens.Settings{Key: secret, PreviousKey: secret}},
		"the same name for another": {"PreviousKey", tokens.Settings{Key: secret, KeyID: "a", PreviousKey: newSecret(), PreviousKeyID: "a"}},
	} {
		test.settings.Issuer = issuer
		_, err := tokens.New(test.settings)
		if invalid, isInvalid := errors.AsType[tokens.InvalidSetting](err); !isInvalid || invalid.Name != test.wrong || !strings.HasPrefix(err.Error(), test.wrong+": ") || test.settings.Key != "" && strings.Contains(err.Error(), test.settings.Key) {
			t.Errorf("%s: got %q, %v", name, invalid.Name, err)
		}
		if test.wrong == "Key" && !strings.Contains(err.Error(), "openssl") {
			t.Errorf("%s: it doesn't say how to make a key: %v", name, err)
		}
	}
	_, err = tokens.New(tokens.Settings{Key: secret})
	if invalid, _ := errors.AsType[tokens.InvalidSetting](err); invalid.Name != "Issuer" {
		t.Errorf("no issuer: got %v", err)
	}
}
