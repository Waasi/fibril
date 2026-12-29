package password

import "time"

const (
	DefaultResetPath     = "/reset-password"
	DefaultResetLifetime = 30 * time.Minute
	DefaultMinimumLength = 12
	TokenParameter       = "token"

	CheckAlways    = "always"
	CheckOnRefresh = "refresh"

	maximumLength      = 256
	maximumEmailLength = 254
	maximumMemory      = 1 << 20
	maximumPasses      = 64
	saltLength         = 16
	keyLength          = 32
	renewals           = 30
	attempts           = 3
	cleanupTimeout     = 5 * time.Second
)
