package auth_test

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/models/auth"
)

const day = 24 * time.Hour

func TestSettingsKeepInvalidatedSessionsAsLongAsTheirTokens(t *testing.T) {
	for _, test := range []struct{ given, want auth.Settings }{
		{auth.Settings{}, auth.Settings{RefreshLifetime: 30 * day, Retention: 30 * day, GraceWindow: 10 * time.Second}},
		{auth.Settings{RefreshLifetime: day}, auth.Settings{RefreshLifetime: day, Retention: 30 * day, GraceWindow: 10 * time.Second}},
		{auth.Settings{RefreshLifetime: 60 * day}, auth.Settings{RefreshLifetime: 60 * day, Retention: 60 * day, GraceWindow: 10 * time.Second}},
		{auth.Settings{RefreshLifetime: day, Retention: day}, auth.Settings{RefreshLifetime: day, Retention: day, GraceWindow: 10 * time.Second}},
		{auth.Settings{RefreshLifetime: 1500 * time.Millisecond, Retention: 1500 * time.Millisecond}, auth.Settings{RefreshLifetime: 1500 * time.Millisecond, Retention: 2 * time.Second, GraceWindow: 10 * time.Second}},
		{auth.Settings{GraceWindow: time.Minute}, auth.Settings{RefreshLifetime: 30 * day, Retention: 30 * day, GraceWindow: time.Minute}},
	} {
		if got, err := test.given.Complete(); err != nil || got != test.want {
			t.Errorf("%+v: got %+v, %v", test.given, got, err)
		}
	}
	for _, wrong := range []auth.Settings{
		{RefreshLifetime: 2 * day, Retention: day},
		{Retention: day},
		{RefreshLifetime: -1},
		{Retention: -1},
		{Retention: math.MaxInt64},
		{RefreshLifetime: math.MaxInt64},
		{GraceWindow: -1},
		{GraceWindow: time.Minute + 1},
	} {
		if got, err := wrong.Complete(); !errors.Is(err, auth.ErrInvalidSettings) {
			t.Errorf("%+v: got %+v, %v", wrong, got, err)
		}
	}
}

func TestSessionsEndWhenTheyExpireOrAreInvalidated(t *testing.T) {
	now := time.Now()
	for name, test := range map[string]struct {
		session auth.Session
		want    bool
	}{
		"nobody":       {auth.Session{}, false},
		"active":       {auth.Session{ExpiresAt: now.Add(time.Second)}, true},
		"expiring now": {auth.Session{ExpiresAt: now}, false},
		"expired":      {auth.Session{ExpiresAt: now.Add(-time.Second)}, false},
		"invalidated":  {auth.Session{ExpiresAt: now.Add(time.Second), InvalidatedAt: now}, false},
	} {
		if got := test.session.IsActive(now); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestSessionsNeverShowTheirID(t *testing.T) {
	for name, marshal := range map[string]func(any) ([]byte, error){"JSON": json.Marshal, "XML": xml.Marshal} {
		content, err := marshal(auth.Session{ID: "secret", RefreshToken: "secret", FamilyID: "family", Kind: auth.PageSession})
		if err != nil || strings.Contains(string(content), "secret") || !strings.Contains(string(content), "family") {
			t.Errorf("%s: got %s, %v", name, content, err)
		}
	}
}

func TestActiveSessionsShowNoInvalidation(t *testing.T) {
	content, err := json.Marshal(auth.Session{FamilyID: "family"})
	if err != nil || strings.Contains(string(content), "invalidatedAt") || !strings.Contains(string(content), `"familyId":"family"`) {
		t.Errorf("got %s, %v", content, err)
	}
}

func TestEveryFieldErrorIsFound(t *testing.T) {
	short := auth.FieldError{Field: "password", Message: "Too short."}
	for name, test := range map[string]struct {
		err  error
		want []auth.FieldError
	}{
		"nothing": {nil, nil},
		"other":   {errors.New("offline"), nil},
		"one":     {fmt.Errorf("sign up: %w", auth.ErrEmailTaken), []auth.FieldError{auth.ErrEmailTaken}},
		"several": {errors.Join(auth.ErrInvalidEmail, errors.New("offline"), errors.Join(short)), []auth.FieldError{auth.ErrInvalidEmail, short}},
	} {
		if got := auth.FieldErrors(test.err); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
