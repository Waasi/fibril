package mongo

import "regexp"

var hostPattern = regexp.MustCompile(`^(?:[\w.%-]+|\[[\w:.%]+\])(?::\d+)?$`)
