package ses_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"

	"github.com/waasi/fibril/pkgs/mail"
	"github.com/waasi/fibril/pkgs/mail/ses"
)

type content struct{ Data, Charset string }

type sentEmail struct {
	FromEmailAddress string
	Destination      struct{ ToAddresses []string }
	Content          struct {
		Simple struct {
			Subject content
			Body    struct {
				Text content
				Html *content
			}
		}
	}
}

func configure(t *testing.T, endpoint string) {
	t.Helper()
	for name, value := range map[string]string{
		"AWS_ENDPOINT_URL_SESV2":      endpoint,
		"AWS_REGION":                  "eu-west-1",
		"AWS_ACCESS_KEY_ID":           "key",
		"AWS_SECRET_ACCESS_KEY":       "secret",
		"AWS_SESSION_TOKEN":           "",
		"AWS_PROFILE":                 "",
		"AWS_CONFIG_FILE":             os.DevNull,
		"AWS_SHARED_CREDENTIALS_FILE": os.DevNull,
	} {
		t.Setenv(name, value)
	}
}

func TestEmailsReachSES(t *testing.T) {
	var got sentEmail
	var authorization, path string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		authorization, path = request.Header.Get("Authorization"), request.Method+" "+request.URL.Path
		if err := json.NewDecoder(request.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"MessageId":"1"}`)
	}))
	defer server.Close()
	configure(t, server.URL)
	mailer, err := ses.New(t.Context(), "Café <shop@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range []string{"<p>Olá</p>", ""} {
		got = sentEmail{}
		if err := mailer.Send(t.Context(), mail.Message{To: "Zoë <zoe@example.com>", Subject: "Olá 🎉", Text: "Olá", HTML: page}); err != nil {
			t.Fatal(err)
		}
		var want sentEmail
		want.FromEmailAddress = "=?utf-8?q?Caf=C3=A9?= <shop@example.com>"
		want.Destination.ToAddresses = []string{"=?utf-8?q?Zo=C3=AB?= <zoe@example.com>"}
		want.Content.Simple.Subject = content{"Olá 🎉", "UTF-8"}
		want.Content.Simple.Body.Text = content{"Olá", "UTF-8"}
		if page != "" {
			want.Content.Simple.Body.Html = &content{page, "UTF-8"}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got  %+v\nwant %+v", got, want)
		}
	}
	if path != "POST /v2/email/outbound-emails" || !strings.Contains(authorization, "Credential=key/") || !strings.Contains(authorization, "/eu-west-1/ses/") {
		t.Errorf("got %s signed with %s", path, authorization)
	}
}

func TestRefusalsFromSESAreReturned(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("X-Amzn-Errortype", "MessageRejected")
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(writer, `{"message":"Email address is not verified."}`)
	}))
	defer server.Close()
	configure(t, server.URL)
	mailer, err := ses.New(t.Context(), "shop@example.com")
	if err != nil {
		t.Fatal(err)
	}
	err = mailer.Send(t.Context(), mail.Message{To: "ada@example.com", Subject: "Hi", Text: "Hello"})
	var rejected *types.MessageRejected
	if !errors.As(err, &rejected) || !strings.Contains(err.Error(), "not verified") {
		t.Errorf("got %v", err)
	}
}

func TestMissingSettingsAreReportedAtStartup(t *testing.T) {
	configure(t, "")
	for _, from := range []string{"", "shop", "a@example.com, b@example.com"} {
		if _, err := ses.New(t.Context(), from); !errors.Is(err, ses.ErrNotConfigured) || !strings.Contains(err.Error(), "sender") {
			t.Errorf("%q: got %v", from, err)
		}
	}
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
	if _, err := ses.New(t.Context(), "shop@example.com"); !errors.Is(err, ses.ErrNotConfigured) || !strings.Contains(err.Error(), "AWS_REGION") {
		t.Errorf("got %v", err)
	}
	t.Setenv("AWS_REGION", "eu-west-1")
	t.Setenv("AWS_PROFILE", "missing")
	if _, err := ses.New(t.Context(), "shop@example.com"); !errors.Is(err, ses.ErrNotConfigured) {
		t.Errorf("got %v", err)
	}
}
