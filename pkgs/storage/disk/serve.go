package disk

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/storage"
)

func (store *Storage) Serve(key string, request models.FileRequest) (models.FileAnswer, error) {
	method := request.Method
	if method == http.MethodHead {
		method = http.MethodGet
	}
	parameters := maps.Clone(request.Parameters)
	signature := parameters.Get(signatureParameter)
	parameters.Del(signatureParameter)
	if !hmac.Equal([]byte(signature), []byte(store.signature(method, key, parameters))) {
		return refusal(http.StatusForbidden, "This link is not valid"), nil
	}
	expires, err := strconv.ParseInt(parameters.Get(expiresParameter), 10, 64)
	if err != nil || !time.Now().Before(time.Unix(expires, 0)) {
		return refusal(http.StatusForbidden, "This link has expired"), nil
	}
	if method == http.MethodPut {
		return store.receive(key, parameters, request)
	}
	return store.send(key)
}

func (store *Storage) receive(key string, parameters url.Values, request models.FileRequest) (models.FileAnswer, error) {
	size, sizeErr := strconv.Atoi(parameters.Get(sizeParameter))
	offset, offsetErr := strconv.ParseInt(parameters.Get(offsetParameter), 10, 64)
	if err := errors.Join(sizeErr, offsetErr); err != nil {
		return models.FileAnswer{}, err
	}
	content := request.Body()
	if len(content) != size || request.ContentType != parameters.Get(typeParameter) {
		return refusal(http.StatusForbidden, "This link is for another size or type"), nil
	}
	store.mutex.RLock()
	defer store.mutex.RUnlock()
	partial, err := os.OpenFile(store.path(key)+partialSuffix, os.O_WRONLY, fileMode)
	if errors.Is(err, fs.ErrNotExist) {
		return refusal(http.StatusNotFound, "This upload is over"), nil
	}
	if err != nil {
		return models.FileAnswer{}, err
	}
	_, err = partial.WriteAt(content, offset)
	if err = errors.Join(err, partial.Close()); err != nil {
		return models.FileAnswer{}, err
	}
	if err := os.WriteFile(store.marker(key, offset), nil, fileMode); err != nil {
		return models.FileAnswer{}, err
	}
	return models.FileAnswer{Status: http.StatusNoContent}, nil
}

func (store *Storage) send(key string) (models.FileAnswer, error) {
	known, err := store.readDetails(key)
	if err == nil {
		_, err = os.Stat(store.path(key))
	}
	if errors.Is(err, fs.ErrNotExist) {
		return refusal(http.StatusNotFound, "This file doesn't exist"), nil
	}
	if err != nil {
		return models.FileAnswer{}, err
	}
	headers := map[string]string{
		"Content-Type":            known.Type,
		"Content-Security-Policy": contentPolicy,
		"X-Content-Type-Options":  "nosniff",
		"Cache-Control":           privateCacheControl,
	}
	if known.Disposition != "" {
		headers["Content-Disposition"] = known.Disposition
	}
	return models.FileAnswer{Status: http.StatusOK, File: store.path(key), Headers: headers}, nil
}

func (store *Storage) sign(method, key string, expires time.Time, values map[string]string) string {
	parameters := url.Values{expiresParameter: {strconv.FormatInt(expires.Unix(), 10)}}
	for name, value := range values {
		parameters.Set(name, value)
	}
	signature := store.signature(method, key, parameters)
	parameters.Set(signatureParameter, signature)
	return storage.Path + key + "?" + parameters.Encode()
}

func (store *Storage) signature(method, key string, parameters url.Values) string {
	digest := hmac.New(sha256.New, store.secret)
	digest.Write([]byte(method + "\n" + key + "\n" + parameters.Encode()))
	return base64.RawURLEncoding.EncodeToString(digest.Sum(nil))
}

func refusal(status int, problem string) models.FileAnswer {
	return models.FileAnswer{Status: status, Problem: problem}
}
