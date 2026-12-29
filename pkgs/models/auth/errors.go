package auth

import "errors"

var (
	ErrInvalidToken    = errors.New("invalid reset token")
	ErrInvalidSession  = errors.New("invalid session")
	ErrInvalidRefresh  = errors.New("the refresh token was used, has expired or was signed out")
	ErrReusedToken     = errors.New("a refresh token was used twice")
	ErrInvalidWebhook  = errors.New("the webhook is not signed by the sign-in provider")
	ErrInvalidSettings = errors.New("invalid session settings")
)
