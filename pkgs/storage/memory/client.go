package memory

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

func (store *Storage) Client() *http.Client {
	return &http.Client{Transport: store}
}

func (store *Storage) RoundTrip(request *http.Request) (*http.Response, error) {
	var content []byte
	if request.Body != nil {
		received, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		content = received
		if err := request.Body.Close(); err != nil {
			return nil, err
		}
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	recorder := httptest.NewRecorder()
	store.answer(recorder, request, content)
	response := recorder.Result()
	response.Request = request
	return response, nil
}

func (store *Storage) answer(writer http.ResponseWriter, request *http.Request, content []byte) {
	signed, isKnown := store.links[request.URL.Query().Get("signature")]
	isRead := request.Method == http.MethodGet || request.Method == http.MethodHead
	if !isKnown || !strings.HasPrefix(request.URL.String(), address+signed.key+"?") || time.Now().After(signed.expires) || isRead != (signed.method == http.MethodGet) {
		http.Error(writer, "this link is not valid", http.StatusForbidden)
		return
	}
	if isRead {
		store.send(writer, request, signed.key)
		return
	}
	if int64(len(content)) != signed.size || request.Header.Get("Content-Type") != signed.mediaType {
		http.Error(writer, "this link is for another size or type", http.StatusForbidden)
		return
	}
	parts := store.uploads[signed.key]
	if parts == nil {
		http.Error(writer, "this upload is over", http.StatusNotFound)
		return
	}
	parts[signed.offset] = content
}

func (store *Storage) send(writer http.ResponseWriter, request *http.Request, key string) {
	found := store.files[key]
	if found == nil {
		http.Error(writer, "there is no such file", http.StatusNotFound)
		return
	}
	writer.Header().Set("Content-Type", found.mediaType)
	if found.disposition != "" {
		writer.Header().Set("Content-Disposition", found.disposition)
	}
	http.ServeContent(writer, request, "", time.Time{}, bytes.NewReader(found.content))
}
