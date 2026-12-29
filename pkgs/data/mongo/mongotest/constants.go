package mongotest

import "time"

const (
	AddressVariable  = "FIBRIL_TEST_MONGO_URI"
	RequiredVariable = "FIBRIL_TEST_MONGO_REQUIRED"

	cleanupTimeout  = 10 * time.Second
	requiredTimeout = 30 * time.Second
)
