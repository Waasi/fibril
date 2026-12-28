package mailtest_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/waasi/fibril/pkgs/mail"
	"github.com/waasi/fibril/pkgs/mail/mailtest"
)

type recorder struct {
	testing.TB
	failures []string
}

func (recorder *recorder) Helper() {}

func (recorder *recorder) Fatal(values ...any) {
	recorder.failures = append(recorder.failures, fmt.Sprint(values...))
}

func (recorder *recorder) Fatalf(format string, values ...any) {
	recorder.failures = append(recorder.failures, fmt.Sprintf(format, values...))
}

func TestSentEmailsAreKeptInOrder(t *testing.T) {
	mailer, empty := mailtest.New(), &recorder{TB: t}
	if mailer.Last(empty); len(empty.failures) != 1 {
		t.Errorf("an empty outbox: %v", empty.failures)
	}
	for _, subject := range []string{"First", "Second"} {
		if err := mailer.Send(t.Context(), mail.Message{To: "ada@example.com", Subject: subject, Text: "Hello"}); err != nil {
			t.Fatal(err)
		}
	}
	sent := mailer.Sent()
	if len(sent) != 2 || sent[0].Subject != "First" || mailer.Last(t).Subject != "Second" {
		t.Errorf("got %+v", sent)
	}
	if sent[0].Subject = "Changed"; mailer.Sent()[0].Subject != "First" {
		t.Error("changing the result changed the outbox")
	}
}

func TestEmailsCanBeSentAtTheSameTime(t *testing.T) {
	mailer := mailtest.New()
	var requests sync.WaitGroup
	for range 20 {
		requests.Go(func() {
			if err := mailer.Send(t.Context(), mail.Message{To: "ada@example.com", Subject: "Hi", Text: "Hello"}); err != nil {
				t.Error(err)
			}
		})
	}
	requests.Wait()
	if sent := mailer.Sent(); len(sent) != 20 {
		t.Errorf("kept %d", len(sent))
	}
}

func TestLinkFindsTheOnlyLink(t *testing.T) {
	const link = "https://example.com/reset?token=a&next=%2F"
	page := `<style>a { background: url("x") }</style><a href="https://example.com/reset?token=a&amp;next=%2F">Reset</a>`
	for name, test := range map[string]struct {
		message mail.Message
		want    string
	}{
		"text":            {mail.Message{Text: "Open " + link + "\nBye"}, link},
		"both":            {mail.Message{Text: "Open " + link, HTML: page}, link},
		"repeated":        {mail.Message{Text: link + " " + link, HTML: page + page}, link},
		"end of sentence": {mail.Message{Text: "Reset it at " + link + ".", HTML: page}, link},
		"in parentheses":  {mail.Message{Text: "Reset it (" + link + "), or don't."}, link},
		"no link":         {mail.Message{Text: "Hello", HTML: page}, ""},
		"two links":       {mail.Message{Text: link + " https://example.com"}, ""},
		"no HTML link":    {mail.Message{Text: link, HTML: "<p>Hello</p>"}, ""},
		"different link":  {mail.Message{Text: "https://example.com/other", HTML: page}, ""},
	} {
		watched := &recorder{TB: t}
		if got := mailtest.Link(watched, test.message); got != test.want || (len(watched.failures) == 0) != (test.want != "") {
			t.Errorf("%s: got %q, %v", name, got, watched.failures)
		}
	}
}
