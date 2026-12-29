package records

import (
	"crypto/subtle"
	"strings"
	"time"

	"github.com/waasi/fibril/pkgs/models/auth"
)

func SplitToken(token string) (selector, secret string) {
	selector, secret, _ = strings.Cut(token, tokenSeparator)
	return selector, secret
}

func (record ResetToken) Accepts(secret string, now time.Time) bool {
	isRight := subtle.ConstantTimeCompare([]byte(record.Digest), []byte(Digest(secret))) == 1
	return isRight && now.Before(record.ExpiresAt)
}

func (record ResetToken) Reset() auth.ResetToken {
	return auth.ResetToken{UserID: record.UserID, Email: record.Email, ExpiresAt: record.ExpiresAt}
}
