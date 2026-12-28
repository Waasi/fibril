package mail_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/mail"
	"github.com/waasi/fibril/pkgs/mail/console"
	"github.com/waasi/fibril/pkgs/mail/mailtest"
	"github.com/waasi/fibril/pkgs/mail/ses"
)

type page func() (string, error)

func (page page) Render(_ context.Context, writer io.Writer) error {
	content, err := page()
	if err != nil {
		return err
	}
	_, err = io.WriteString(writer, content)
	return err
}

func welcome() mail.Message {
	return mail.Message{To: "ada@example.com", Subject: "Welcome", Text: "Hello", HTML: "<p>Hello</p>"}
}

func newSES(t *testing.T) ses.Mailer {
	t.Helper()
	t.Setenv("AWS_REGION", "eu-west-1")
	t.Setenv("AWS_ENDPOINT_URL_SESV2", "http://127.0.0.1:1")
	mailer, err := ses.New(t.Context(), "shop@example.com")
	if err != nil {
		t.Fatal(err)
	}
	return mailer
}

func TestEveryMailerRefusesInvalidMessages(t *testing.T) {
	mailers := map[string]mail.Mailer{"console": console.New(io.Discard), "mailtest": mailtest.New(), "ses": newSES(t)}
	for problem, spoil := range map[string]func(message *mail.Message){
		"no recipient":            func(message *mail.Message) { message.To = "" },
		"malformed recipient":     func(message *mail.Message) { message.To = "ada" },
		"two recipients":          func(message *mail.Message) { message.To = "ada@example.com, grace@example.com" },
		"line break in recipient": func(message *mail.Message) { message.To = "Ada\r\n <ada@example.com>" },
		"no subject":              func(message *mail.Message) { message.Subject = " " },
		"line break in subject":   func(message *mail.Message) { message.Subject = "Hi\nBcc: grace@example.com" },
		"no text":                 func(message *mail.Message) { message.Text = "\n" },
	} {
		message := welcome()
		spoil(&message)
		for name, mailer := range mailers {
			if err := mailer.Send(t.Context(), message); !errors.Is(err, mail.ErrInvalidMessage) {
				t.Errorf("%s, %s: got %v", name, problem, err)
			}
		}
	}
}

func TestMessagesMayHaveNamesAccentsAndNoHTML(t *testing.T) {
	message := welcome()
	message.To, message.Subject, message.HTML = "Zoë <zoe@example.com>", "Bienvenue, Zoë 🎉", ""
	if err := message.Check(); err != nil {
		t.Error(err)
	}
}

func TestSendRendersThePage(t *testing.T) {
	mailer := mailtest.New()
	if err := mail.Send(t.Context(), mailer, "ada@example.com", "Welcome", "Hello", page(func() (string, error) { return "<p>Hello</p>", nil })); err != nil {
		t.Fatal(err)
	}
	if err := mail.Send(t.Context(), mailer, "ada@example.com", "Welcome", "Hello", nil); err != nil {
		t.Fatal(err)
	}
	plain := welcome()
	plain.HTML = ""
	if sent := mailer.Sent(); len(sent) != 2 || sent[0] != welcome() || sent[1] != plain {
		t.Errorf("got %+v", sent)
	}
}

func TestSendStopsWhenThePageFails(t *testing.T) {
	mailer, failure := mailtest.New(), errors.New("broken page")
	err := mail.Send(t.Context(), mailer, "ada@example.com", "Welcome", "Hello", page(func() (string, error) { return "", failure }))
	if !errors.Is(err, failure) || len(mailer.Sent()) != 0 {
		t.Errorf("got %v and sent %d", err, len(mailer.Sent()))
	}
}

func TestTheConsoleShowsTheTextAndItsLinks(t *testing.T) {
	var output strings.Builder
	message := welcome()
	message.Text = "Open https://example.com/reset?a=1&b=2"
	if err := console.New(&output).Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"ada@example.com", "Welcome", "https://example.com/reset?a=1&b=2"} {
		if !strings.Contains(output.String(), text) {
			t.Errorf("%q is missing from:\n%s", text, output.String())
		}
	}
	if strings.Contains(output.String(), "<p>") {
		t.Errorf("the HTML was printed:\n%s", output.String())
	}
}

func TestMailersStopWhenTheRequestIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for name, mailer := range map[string]mail.Mailer{"console": console.New(io.Discard), "mailtest": mailtest.New(), "ses": newSES(t)} {
		if err := mailer.Send(ctx, welcome()); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
