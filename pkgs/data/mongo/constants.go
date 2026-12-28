package mongo

import "time"

const (
	AddressVariable  = "MONGO_URI"
	DatabaseVariable = "MONGO_DB"

	environmentFilename = ".env"
	historyCollection   = "schema_migrations"
	pingTimeout         = 2 * time.Second

	idField        = "_id"
	createdAtField = "createdAt"
	updatedAtField = "updatedAt"
)
