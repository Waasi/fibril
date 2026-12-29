package auth

import (
	"math"
	"time"
)

const (
	PageSession Kind = "page"
	APISession  Kind = "api"

	SessionCookie = "session"

	DefaultLifetime = 30 * 24 * time.Hour

	longestRetention = math.MaxInt32 * time.Second
)
