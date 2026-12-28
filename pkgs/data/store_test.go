package data_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
)

type note struct {
	data.Record
	Title string `json:"title" validate:"required"`
}

type memory struct {
	notes map[data.ID]note
}

var _ data.Store[note] = memory{}

func (store memory) Create(_ context.Context, document note) (note, error) {
	if err := data.Validate(document); err != nil {
		return note{}, err
	}
	document.ID = data.ID(fmt.Sprintf("%03d", len(store.notes)+1))
	document.StampCreated(time.Now())
	store.notes[document.ID] = document
	return document, nil
}

func (store memory) Find(_ context.Context, query data.Query) (data.Page[note], error) {
	found := store.matching(query)
	offset, limit := query.Window()
	start := min(offset, int64(len(found)))
	end := min(start+limit, int64(len(found)))
	return data.NewPage(found[start:end], int64(len(found)), query), nil
}

func (store memory) FindOne(_ context.Context, query data.Query) (note, error) {
	if found := store.matching(query); len(found) > 0 {
		return found[0], nil
	}
	return note{}, data.ErrNotFound
}

func (store memory) FindByID(_ context.Context, id data.ID) (note, error) {
	if found, ok := store.notes[id]; ok {
		return found, nil
	}
	return note{}, data.ErrNotFound
}

func (store memory) Count(_ context.Context, query data.Query) (int64, error) {
	return int64(len(store.matching(query))), nil
}

func (store memory) UpdateByID(ctx context.Context, id data.ID, document note) (note, error) {
	current, err := store.FindByID(ctx, id)
	if err != nil {
		return note{}, err
	}
	if err := data.Validate(document); err != nil {
		return note{}, err
	}
	document.Record = current.Record
	document.StampUpdated(time.Now())
	store.notes[id] = document
	return document, nil
}

func (store memory) DeleteByID(_ context.Context, id data.ID) error {
	if _, ok := store.notes[id]; !ok {
		return data.ErrNotFound
	}
	delete(store.notes, id)
	return nil
}

func (store memory) matching(query data.Query) []note {
	var found []note
	for _, candidate := range store.notes {
		if !slices.ContainsFunc(query.Conditions, func(condition data.Condition) bool { return candidate.Title != condition.Value }) {
			found = append(found, candidate)
		}
	}
	slices.SortFunc(found, func(left, right note) int { return cmp.Compare(left.ID, right.ID) })
	return found
}

func notesHandler(store data.Store[note]) http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET /notes", func(writer http.ResponseWriter, request *http.Request) {
		page, err := store.Find(request.Context(), data.Query{}.PageSize(2))
		answer(writer, page, err)
	})
	routes.HandleFunc("POST /notes", func(writer http.ResponseWriter, request *http.Request) {
		created, err := store.Create(request.Context(), note{Title: request.FormValue("title")})
		answer(writer, created, err)
	})
	routes.HandleFunc("GET /notes/{id}", func(writer http.ResponseWriter, request *http.Request) {
		found, err := store.FindByID(request.Context(), data.ID(request.PathValue("id")))
		answer(writer, found, err)
	})
	routes.HandleFunc("DELETE /notes/{id}", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, nil, store.DeleteByID(request.Context(), data.ID(request.PathValue("id"))))
	})
	return routes
}

func answer(writer http.ResponseWriter, body any, err error) {
	if fields, ok := data.FieldErrorsOf(err); ok {
		writer.WriteHeader(http.StatusUnprocessableEntity)
		body = fields
	} else if errors.Is(err, data.ErrNotFound) {
		writer.WriteHeader(http.StatusNotFound)
	}
	_ = json.NewEncoder(writer).Encode(body)
}

func TestHandlersNeedOnlyTheStoreInterface(t *testing.T) {
	handler := notesHandler(memory{notes: map[data.ID]note{}})
	for _, step := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"POST", "/notes?title=", 422, `"title":"Title is required."`},
		{"POST", "/notes?title=one", 200, `"id":"001"`},
		{"POST", "/notes?title=two", 200, `"id":"002"`},
		{"POST", "/notes?title=three", 200, `"id":"003"`},
		{"GET", "/notes", 200, `"total":3,"page":1,"pageSize":2,"hasMore":true`},
		{"GET", "/notes/002", 200, `"title":"two"`},
		{"DELETE", "/notes/002", 200, "null"},
		{"GET", "/notes/002", 404, ""},
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(step.method, step.path, nil))
		if recorder.Code != step.status || !strings.Contains(recorder.Body.String(), step.body) {
			t.Errorf("%s %s: %d %s", step.method, step.path, recorder.Code, recorder.Body)
		}
	}
}
