package password

import "time"

const (
	DefaultResetPath     = "/reset-password"
	DefaultResetLifetime = 30 * time.Minute
	DefaultMinimumLength = 12
	TokenParameter       = "token"

	Argon2id = "argon2id"
	Bcrypt   = "bcrypt"
	PBKDF2   = "pbkdf2-sha256"

	CheckAlways    = "always"
	CheckOnRefresh = "refresh"

	maximumLength      = 256
	maximumEmailLength = 254
	maximumMemory      = 1 << 20
	maximumPasses      = 64
	maximumIterations  = 10_000_000
	defaultIterations  = 600_000
	saltLength         = 16
	keyLength          = 32
	renewals           = 30
	attempts           = 3
	cleanupTimeout     = 5 * time.Second

	defaultBcryptCost   = 12
	maximumBcryptCost   = 20
	maximumBcryptLength = 72
	bcryptHashLength    = 60
)
