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

func TestControlsAreSubmittedLikeABrowser(t *testing.T) {
	for source, want := range map[string]url.Values{
		`<select name="a"><option disabled>None<option>Light  red<option value="b">Blue</select>`:                                             {"a": {"Light red"}},
		`<select name="a"><option>Red<option selected>Blue</select>`:                                                                          {"a": {"Blue"}},
		`<select name="a"><option selected value="">Any<option selected>Blue</select>`:                                                        {"a": {"Blue"}},
		`<select name="a" multiple><option selected>Red<option>Green<option value="b" selected>Blue</select>`:                                 {"a": {"Red", "b"}},
		`<select name="a"><optgroup disabled><option>Red</optgroup><option>Blue</select>`:                                                     {"a": {"Blue"}},
		`<select name="a" multiple><option>Red</select><select name="b" size="3"><option>Red</select><select name="c"></select>`:              {},
		`<select name="a"><option selected disabled>Pick one<option>Red</select>`:                                                             {},
		`<input name="a" value="1" disabled><fieldset disabled><input name="b" value="1"></fieldset><textarea name="c" disabled>1</textarea>`: {},
		`<input name="a" type="SUBMIT" value="1"><input name="b" type="button" value="1"><input name="c" type="checkbox" checked>`:            {"c": {"on"}},
	} {
		if got := conventionstest.Page(t, page(source)).Form(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s\ngot %v, want %v", source, got, want)
		}
	}
}

func TestAnswersAreCheckedAgainstTheAcceptedType(t *testing.T) {
	for _, test := range []struct {
		accept, contentType string
		isAccepted          bool
	}{
		{"", "text/plain", true},
		{"*/*", "text/html; charset=utf-8", true},
		{"text/html,*/*;q=0.8", "text/html", true},
		{"text/html;q=0.9", "text/html; charset=utf-8", true},
		{"text/xml", "application/xml; charset=utf-8", true},
		{"application/xml", "text/xml", true},
		{"application/json", "text/html", false},
		{"text/xml", "text/html", false},
		{"application/json", "", false},
	} {
		app := fiber.New()
		app.Get("/", func(ctx fiber.Ctx) error {
			ctx.Set("Content-Type", test.contentType)
			return ctx.Send([]byte("{}"))
		})
		record := &recorder{TB: t}
		conventionstest.New(record, app).Get("/", test.accept).Expect(200)
		if isAccepted := len(record.problems) == 0; isAccepted != test.isAccepted {
			t.Errorf("%q answered with %q: %q", test.accept, test.contentType, record.problems)
		}
	}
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

func TestSignInIsToldApartFromOtherAnswers(t *testing.T) {
	app := fiber.New()
	app.Get("/api", func(ctx fiber.Ctx) error { return ctx.SendStatus(fiber.StatusUnauthorized) })
	app.Get("/page", func(ctx fiber.Ctx) error {
		return ctx.Redirect().Status(fiber.StatusSeeOther).To("/sign-in?return_to=%2Fpage")
	})
	app.Get("/saved", func(ctx fiber.Ctx) error { return ctx.Redirect().Status(fiber.StatusSeeOther).To("/orders/1") })
	app.Get("/similar", func(ctx fiber.Ctx) error { return ctx.Redirect().Status(fiber.StatusSeeOther).To("/sign-in-help") })
	app.Get("/open", func(ctx fiber.Ctx) error { return ctx.SendString("open") })
	for _, test := range []struct {
		path, accept string
		isAsked      bool
	}{
		{"/api", conventionstest.JSON, true},
		{"/api", conventionstest.XML, true},
		{"/api", "", true},
		{"/api", conventionstest.HTML, false},
		{"/page", conventionstest.HTML, true},
		{"/page", conventionstest.JSON, false},
		{"/saved", conventionstest.HTML, false},
		{"/similar", conventionstest.HTML, false},
		{"/open", conventionstest.HTML, false},
		{"/open", conventionstest.JSON, false},
	} {
		record := &recorder{TB: t}
		conventionstest.New(record, app).Get(test.path, test.accept).AsksToSignIn("/sign-in")
		if (len(record.problems) == 0) != test.isAsked {
			t.Errorf("%s as %q: got %q", test.path, test.accept, record.problems)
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
	app.Get("/token", func(ctx fiber.Ctx) error { return ctx.SendString("token " + ctx.Get("Authorization") + ".") })
	sample := conventionstest.New(t, app)
	sample.Get("/", "").Expect(200).Hides("one")
	sample.SubmitForm("/", url.Values{"title": {"one"}}).Shows("http://example.com same-origin")
	sample.Get("/", "").Expect(200).Shows("seen one")
	sample.WithBearer("abc").Get("/token", "").Shows("token Bearer abc.")
	sample.Get("/token", "").Shows("token .")
	sample.From("https://elsewhere.example").SubmitForm("/", nil).Shows("https://elsewhere.example cross-site")
}
