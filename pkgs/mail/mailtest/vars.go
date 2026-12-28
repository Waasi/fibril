package mailtest

import "regexp"

var (
	textLink = regexp.MustCompile(`https?://[^\s<>"]+`)
	pageLink = regexp.MustCompile(`href="(https?://[^"]+)"`)
)
