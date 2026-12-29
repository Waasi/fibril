package clerkpage_test

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/waasi/fibril/pkgs/clerk/clerkpage"
)

func keyFor(host string) string {
	return "pk_test_" + base64.StdEncoding.EncodeToString([]byte(host+"$"))
}

func TestPagesUseTheInstanceOfTheirKey(t *testing.T) {
	key := keyFor("clerk.example.test")
	settings, err := clerkpage.New(key, "https://clerk.example.test/")
	if err != nil || settings != (clerkpage.Settings{PublishableKey: key, FrontendURL: "https://clerk.example.test"}) {
		t.Errorf("got %+v, %v", settings, err)
	}
	if proxied, err := clerkpage.New(key, "https://example.test/__clerk"); err != nil || proxied.FrontendURL != "https://example.test/__clerk" {
		t.Errorf("a proxy: got %+v, %v", proxied, err)
	}
	if got := clerkpage.Of(clerkpage.With(t.Context(), settings)); got != settings {
		t.Errorf("got %+v", got)
	}
	if got := clerkpage.Of(context.Background()); got != (clerkpage.Settings{}) {
		t.Errorf("without settings: got %+v", got)
	}
}

func TestWrongPublishableKeysAreRefused(t *testing.T) {
	for _, issuer := range []string{"https://clerk.example.test", "https://clerk.example.test/"} {
		if _, err := clerkpage.New(keyFor("other.example.test"), issuer); !errors.Is(err, clerkpage.ErrAnotherInstance) {
			t.Errorf("another instance than %s: got %v", issuer, err)
		}
	}
	for _, key := range []string{"", "sk_test_abc", "pk_test_", "pk_test_%%%", "pk_test_" + base64.StdEncoding.EncodeToString([]byte("clerk.example.test"))} {
		if _, err := clerkpage.New(key, "https://clerk.example.test"); !errors.Is(err, clerkpage.ErrInvalidKey) {
			t.Errorf("%q: got %v", key, err)
		}
	}
}
