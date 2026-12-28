package conventionstest_test

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions/conventionstest"
)

type page string

func (content page) Render(_ context.Context, writer io.Writer) error {
	_, err := io.WriteString(writer, string(content))
	return err
}

type recorder struct {
	testing.TB
	problems []string
}

func (recorder *recorder) Helper() {}

func (recorder *recorder) Errorf(format string, values ...any) {
	recorder.problems = append(recorder.problems, fmt.Sprintf(format, values...))
}

const form = page(`<!doctype html><html><head><title>Hidden</title><style>Hidden</style></head><body>
	<h1>New   <b>note</b></h1><script>Hidden</script>
	<form><input name="title" value="One &amp; two"><input type="hidden" name="paid" value="false"><input type="checkbox" name="paid" value="true" checked>
	<input type="checkbox" name="sent" value="true"><input type="radio" name="size" value="S" checked><input type="radio" name="size" value="L"><textarea name="body">a
b</textarea><select name="kind"><option value="1">One</option><option value="2" selected>Two</option></select><select name="none"><option value="">None</option></select>
	<template><input name="rows[*]" value="Hidden"></template></form></body></html>`)

func TestPagesAreReadLikeABrowser(t *testing.T) {
	response := conventionstest.Page(t, form).Expect(200).Shows("New note", "Two").Hides("Hidden")
	want := url.Values{"title": {"One & two"}, "paid": {"false", "true"}, "body": {"a\nb"}, "kind": {"2"}, "none": {""}, "size": {"S"}}
	if got := response.Form(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	response.Keeps(url.Values{"paid": {"true"}, "body": {"a\r\nb"}, "unsent": {""}})
}

func TestFailuresSayWhatWentWrong(t *testing.T) {
	record := &recorder{TB: t}
	app := fiber.New()
	app.Get("/", func(ctx fiber.Ctx) error { return ctx.SendString(strings.Repeat("plain ", 1000)) })
	conventionstest.New(record, app).Get("/", conventionstest.JSON).Expect(404).Expect(200).Shows("absent").Hides("plain")
	conventionstest.Page(record, form).Keeps(url.Values{"title": {"Three"}})
	wanted := []string{"want status 404: GET / [application/json]: 200 text/plain", "want application/json", `"absent" is missing`, `"plain" is shown`, `title has ["One & two"], want "Three"`}
	if len(record.problems) != len(wanted) {
		t.Fatalf("got %q", record.problems)
	}
	for index, want := range wanted {
		if !strings.Contains(record.problems[index], want) || len(record.problems[index]) > 3000 {
			t.Errorf("got %q, want %q", record.problems[index], want)
		}
	}
}

func TestRequestsCarryFormsCookiesAndTheirOrigin(t *testing.T) {
	app := fiber.New()
	app.Post("/", func(ctx fiber.Ctx) error {
		ctx.Cookie(&fiber.Cookie{Name: "seen", Value: ctx.FormValue("title")})
		return ctx.SendString(ctx.Get("Origin") + " " + ctx.Get("Sec-Fetch-Site"))
	})
	app.Get("/", func(ctx fiber.Ctx) error { return ctx.SendString("seen " + ctx.Cookies("seen")) })
	sample := conventionstest.New(t, app)
	sample.Get("/", "").Expect(200).Hides("one")
	sample.SubmitForm("/", url.Values{"title": {"one"}}).Shows("http://example.com same-origin")
	sample.Get("/", "").Expect(200).Shows("seen one")
	sample.From("https://elsewhere.example").SubmitForm("/", nil).Shows("https://elsewhere.example cross-site")
}
