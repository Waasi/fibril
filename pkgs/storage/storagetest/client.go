package storagetest

import (
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage"
)

func Client(links storage.Links) *http.Client {
	return &http.Client{
		Transport:     transport{links},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (transport transport) RoundTrip(request *http.Request) (*http.Response, error) {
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
	answer, err := transport.links.Answer(request.Context(), models.FileRequest{
		Method: request.Method, Path: request.URL.Path, Parameters: request.URL.Query(),
		ContentType: request.Header.Get("Content-Type"), Body: func() []byte { return content },
	})
	if err != nil {
		return nil, err
	}
	recorder := httptest.NewRecorder()
	for name, value := range answer.Headers {
		recorder.Header().Set(name, value)
	}
	switch {
	case answer.Status == 0:
		http.Error(recorder, "not a storage link", http.StatusNotFound)
	case answer.Problem != "":
		http.Error(recorder, answer.Problem, answer.Status)
	case answer.File != "":
		http.ServeFile(recorder, request, answer.File)
	default:
		if answer.Location != "" {
			recorder.Header().Set("Location", answer.Location)
		}
		recorder.WriteHeader(answer.Status)
	}
	response := recorder.Result()
	response.Request = request
	return response, nil
}
