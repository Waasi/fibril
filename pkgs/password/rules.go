package password

import (
	"fmt"
	"net/mail"
	"net/netip"
	"strings"
	"unicode/utf8"

	"github.com/waasi/fibril/pkgs/models/auth"
)

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func checkedEmail(email string) (string, error) {
	normalized := NormalizeEmail(email)
	parsed, err := mail.ParseAddress(normalized)
	if err != nil || parsed.Address != normalized || len(normalized) > maximumEmailLength || validate.Var(normalized, "email") != nil {
		return "", auth.ErrInvalidEmail
	}
	return normalized, nil
}

func (settings Settings) checkPassword(password string) error {
	switch length := utf8.RuneCountInString(password); {
	case length < settings.MinimumLength:
		return auth.FieldError{Field: "password", Message: fmt.Sprintf("Password must be at least %d characters long.", settings.MinimumLength)}
	case length > maximumLength:
		return auth.FieldError{Field: "password", Message: fmt.Sprintf("Password must be at most %d characters long.", maximumLength)}
	case settings.Algorithm == Bcrypt && len(password) > maximumBcryptLength:
		return auth.FieldError{Field: "password", Message: fmt.Sprintf("Password must be at most %d characters long. Accented letters and emoji count as more than one.", maximumBcryptLength)}
	}
	return nil
}

func isLocal(host string) bool {
	if address, err := netip.ParseAddr(host); err == nil {
		return address.IsLoopback()
	}
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}
