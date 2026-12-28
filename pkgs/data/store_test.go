package data_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/datatest"
)

type note struct {
	data.Record `bson:",inline"`
	Title       string `json:"title" bson:"title" validate:"required"`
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
	store := datatest.NewStore[note]()
	handler := notesHandler(store)
	send := func(method, path string, status int, body string) {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
		if recorder.Code != status || !strings.Contains(recorder.Body.String(), body) {
			t.Errorf("%s %s: %d %s", method, path, recorder.Code, recorder.Body)
		}
	}
	send("POST", "/notes?title=", 422, `"title":"Title is required."`)
	send("POST", "/notes?title=one", 200, `"title":"one"`)
	saved := datatest.Seed(t, store, note{Title: "two"}, note{Title: "three"})
	path := "/notes/" + saved[0].ID.String()
	send("GET", "/notes", 200, `"total":3,"page":1,"pageSize":2,"hasMore":true`)
	send("GET", path, 200, `"title":"two"`)
	send("DELETE", path, 200, "null")
	send("GET", path, 404, "")
}
