package mongo

import "time"

const (
	AddressVariable  = "MONGO_URI"
	DatabaseVariable = "MONGO_DB"

	environmentFilename = ".env"
	historyCollection   = "schema_migrations"
	sessionsCollection  = "sessions"
	pingTimeout         = 2 * time.Second

	indexOptionsConflict = 85
)
