package clerk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (provider Provider[User]) Receive(ctx context.Context, header func(name string) string, body []byte) error {
	if len(provider.webhookKey) == 0 {
		return ErrWebhooksOff
	}
	if !provider.isSigned(header, body) {
		return auth.ErrInvalidWebhook
	}
	var received event
	if err := json.Unmarshal(body, &received); err != nil {
		return fmt.Errorf("%w: %w", auth.ErrInvalidWebhook, err)
	}
	switch received.Type {
	case userCreated, userUpdated, userDeleted:
	default:
		return nil
	}
	if received.Data.ID == "" {
		return fmt.Errorf("%w: %s has no user ID", auth.ErrInvalidWebhook, received.Type)
	}
	if received.Type == userDeleted {
		return provider.remove(ctx, received.Data.ID)
	}
	_, err := provider.sync(ctx, received.Data.ID)
	if !errors.Is(err, models.ErrNotFound) {
		return err
	}
	if received.Type == userCreated {
		return provider.remove(ctx, received.Data.ID)
	}
	return nil
}

func (provider Provider[User]) isSigned(header func(name string) string, body []byte) bool {
	for _, prefix := range []string{"svix-", "webhook-"} {
		id, timestamp, signatures := header(prefix+"id"), header(prefix+"timestamp"), header(prefix+"signature")
		if id != "" && isRecent(timestamp) && provider.matches(id+"."+timestamp+"."+string(body), signatures) {
			return true
		}
	}
	return false
}

func (provider Provider[User]) matches(content, signatures string) bool {
	signer := hmac.New(sha256.New, provider.webhookKey)
	_, _ = signer.Write([]byte(content))
	want := signer.Sum(nil)
	for signature := range strings.FieldsSeq(signatures) {
		encoded, isKnown := strings.CutPrefix(signature, signatureVersion)
		got, err := base64.StdEncoding.DecodeString(encoded)
		if isKnown && err == nil && hmac.Equal(got, want) {
			return true
		}
	}
	return false
}

func isRecent(timestamp string) bool {
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	return err == nil && time.Since(time.Unix(seconds, 0)).Abs() <= webhookTolerance
}
