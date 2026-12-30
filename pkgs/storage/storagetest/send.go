package storagetest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/waasi/fibril/pkgs/storage"
)

func Send(ctx context.Context, client *http.Client, link storage.Link, content []byte) error {
	for _, part := range link.Parts {
		if err := SendPart(ctx, client, part, content[part.Offset:part.Offset+part.Size]); err != nil {
			return err
		}
	}
	return nil
}

func SendPart(ctx context.Context, client *http.Client, part storage.Part, content []byte) error {
	request, err := http.NewRequestWithContext(ctx, part.Method, part.URL, bytes.NewReader(content))
	if err != nil {
		return err
	}
	for name, value := range part.Headers {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	answer, err := io.ReadAll(response.Body)
	if err = errors.Join(err, response.Body.Close()); err != nil {
		return err
	}
	if response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%w: %d %.200s", ErrRefused, response.StatusCode, answer)
	}
	return nil
}
