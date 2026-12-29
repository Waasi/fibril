package mongo

import "time"

const (
	AddressVariable  = "MONGO_URI"
	DatabaseVariable = "MONGO_DB"

	environmentFilename = ".env"
	historyCollection   = "schema_migrations"
	sessionsCollection  = "sessions"
	passwordsCollection = "passwords"
	resetsCollection    = "password_resets"
	pingTimeout         = 2 * time.Second
	cleanupTimeout      = 5 * time.Second
	cleanupAttempts     = 3

	indexOptionsConflict = 85
)
