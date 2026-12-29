package conventions

import "time"

const (
	RoutesFileVariable = "FIBRIL_ROUTES_FILE"

	ReturnParameter = "return_to"

	bearerScheme      = "Bearer"
	noticeKey         = "notice"
	trackerKey        = "fibril.background"
	shutdownTimeout   = 10 * time.Second
	backgroundTimeout = 30 * time.Second
	shortestWindow    = time.Second
	networkBits       = 64
)
