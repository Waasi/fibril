package conventionstest

import "time"

const (
	HTML = "text/html"
	JSON = "application/json"
	XML  = "application/xml"

	formType   = "application/x-www-form-urlencoded"
	ownOrigin  = "http://example.com"
	timeout    = 30 * time.Second
	shownBytes = 2_000
)
