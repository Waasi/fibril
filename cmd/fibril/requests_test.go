package main

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/conventions/conventionstest"
	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/datatest"
	"github.com/waasi/fibril/pkgs/data/forms"
)

type note struct {
	data.Record `bson:",inline"`
	Title       string  `json:"title" bson:"title" validate:"required"`
	OwnerID     data.ID `json:"ownerId" bson:"ownerId"`
}

type notePage struct {
	title  string
	errors data.FieldErrors
}

func (page notePage) Render(_ context.Context, writer io.Writer) error {
	_, err := fmt.Fprintf(writer, `<form><input name="title" value="%s"></form><p>%s</p>`, html.EscapeString(page.title), html.EscapeString(fmt.Sprint(page.errors)))
	return err
}

func submitNote(ctx fiber.Ctx, current note, save func(context.Context, note) (note, error)) error {
	return forms.Submit(ctx.Context(), forms.Submission[note]{
		ContentType: ctx.Get(fiber.HeaderContentType),
		Body:        ctx.Body(),
		Document:    current,
		Save:        save,
		Invalid: func(_ note, state forms.State) error {
			ctx.Status(fiber.StatusUnprocessableEntity)
			return conventions.Render(ctx, conventions.HTML(notePage{state.Value("title"), state.Errors()}), conventions.JSON(state.Errors()))
		},
		Saved: func(saved note) error {
			return conventions.Render(ctx, conventions.Redirect("/notes/"+saved.ID.String(), "Saved."), conventions.JSON(saved))
		},
	})
}

func newNotesApp(t *testing.T, store data.Store[note]) conventionstest.App {
	t.Helper()
	app := fiber.New(fiber.Config{ErrorHandler: conventions.ErrorHandler})
	app.Use(conventions.SameOrigin())
	app.Get("/notes/:id", func(ctx fiber.Ctx) error {
		found, err := store.FindByID(ctx.Context(), data.ID(ctx.Params("id")))
		if err != nil {
			return err
		}
		return conventions.Render(ctx, conventions.HTML(notePage{title: found.Title}), conventions.JSON(found))
	})
	app.Post("/notes", func(ctx fiber.Ctx) error { return submitNote(ctx, note{}, store.Create) })
	app.All("/notes/:id", func(ctx fiber.Ctx) error {
		current, err := store.FindByID(ctx.Context(), data.ID(ctx.Params("id")))
		if err != nil {
			return err
		}
		return submitNote(ctx, current, func(ctx context.Context, changed note) (note, error) {
			if changed.Title == "deleted meanwhile" {
				return note{}, errors.Join(store.DeleteByID(ctx, current.ID), data.ErrNotFound)
			}
			return store.UpdateByID(ctx, current.ID, changed)
		})
	})
	return conventionstest.New(t, app)
}

func TestShowingADocument(t *testing.T) {
	store := datatest.NewStore[note]()
	app := newNotesApp(t, store)
	saved := datatest.Seed(t, store, note{Title: "Groceries"})[0]
	app.Get("/notes/"+saved.ID.String(), conventionstest.HTML).Expect(200).Keeps(url.Values{"title": {"Groceries"}})
	app.Get("/notes/"+saved.ID.String(), conventionstest.JSON).Expect(200).Shows(`"title":"Groceries"`)
	app.Get("/notes/nope", conventionstest.HTML).Expect(404).Shows("Not Found")
}

func TestSubmittingADocument(t *testing.T) {
	store := datatest.NewStore[note]()
	app := newNotesApp(t, store)
	app.SubmitForm("/notes", url.Values{"title": {""}}).Expect(422).Shows("Title is required.")
	app.SubmitForm("/notes", url.Values{"title": {"kept"}, "ownerId": {"nope"}}).Expect(422).Shows("not a valid ID").Keeps(url.Values{"title": {"kept"}})
	app.SendJSON("POST", "/notes", map[string]any{"ownerId": "nope"}).Expect(422).Shows(`"title":"Title is required."`)
	app.SendJSON("POST", "/notes", "text").Expect(400).Shows(`"status":400`)
	app.Send("POST", "/notes", conventionstest.HTML).Expect(400).Shows("send a form or JSON")
	app.From("https://elsewhere.example").SubmitForm("/notes", url.Values{"title": {"stolen"}}).Expect(403)
	if count, err := store.Count(t.Context(), data.Query{}); err != nil || count != 0 {
		t.Errorf("%d documents were saved, %v", count, err)
	}

	var saved note
	app.SendJSON("POST", "/notes", note{Title: "one"}).Expect(200).Decode(&saved)
	path := "/notes/" + saved.ID.String()
	app.Follow(app.SubmitForm(path, url.Values{"title": {"two"}}).Expect(303)).Expect(200).Keeps(url.Values{"title": {"two"}})
	app.SubmitForm("/notes/nope", url.Values{"title": {"two"}}).Expect(404)
	app.SendJSON("PUT", path, note{Title: "deleted meanwhile"}).Expect(404).Shows(`"status":404`)
}

func TestFilledFormsAreAcceptedUnchanged(t *testing.T) {
	filled := note{Title: "one", OwnerID: "65a000000000000000000001"}
	parsed, state, err := forms.Parse("application/x-www-form-urlencoded", []byte(forms.Fill(filled).Form().Encode()), note{})
	if err != nil || !state.IsValid() || parsed != filled {
		t.Errorf("got %+v, %v, %v", parsed, state.Errors(), err)
	}
}
