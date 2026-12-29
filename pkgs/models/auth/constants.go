package auth

import (
	"math"
	"time"
)

const (
	PageSession Kind = "page"
	APISession  Kind = "api"

	SessionCookie = "session"

	DefaultLifetime    = 30 * 24 * time.Hour
	DefaultGraceWindow = 10 * time.Second

	longestRetention   = math.MaxInt32 * time.Second
	longestGraceWindow = time.Minute
)
