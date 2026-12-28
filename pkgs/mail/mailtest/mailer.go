package mailtest

import (
	"context"
	"html"
	"slices"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/mail"
)

func (mailer Mailer) Send(ctx context.Context, message mail.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := message.Check(); err != nil {
		return err
	}
	mailer.outbox.mutex.Lock()
	defer mailer.outbox.mutex.Unlock()
	mailer.outbox.sent = append(mailer.outbox.sent, message)
	return nil
}

func (mailer Mailer) Sent() []mail.Message {
	mailer.outbox.mutex.Lock()
	defer mailer.outbox.mutex.Unlock()
	return slices.Clone(mailer.outbox.sent)
}

func (mailer Mailer) Last(t testing.TB) mail.Message {
	t.Helper()
	sent := mailer.Sent()
	if len(sent) == 0 {
		t.Fatal("no email was sent")
		return mail.Message{}
	}
	return sent[len(sent)-1]
}

func Link(t testing.TB, message mail.Message) string {
	t.Helper()
	var links []string
	for _, found := range textLink.FindAllString(message.Text, -1) {
		links = append(links, strings.TrimRight(found, sentencePunctuation))
	}
	links = distinct(links)
	if len(links) != 1 {
		t.Fatalf("the text of %q has %d links, not one: %v", message.Subject, len(links), links)
		return ""
	}
	if message.HTML == "" {
		return links[0]
	}
	var shown []string
	for _, found := range pageLink.FindAllStringSubmatch(message.HTML, -1) {
		shown = append(shown, html.UnescapeString(found[1]))
	}
	if shown = distinct(shown); !slices.Equal(shown, links) {
		t.Fatalf("the text of %q links to %v, but its HTML to %v", message.Subject, links, shown)
		return ""
	}
	return links[0]
}

func distinct(links []string) []string {
	slices.Sort(links)
	return slices.Compact(links)
}
