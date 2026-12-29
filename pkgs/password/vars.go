package password

import "encoding/base64"

var (
	DefaultCost = Cost{Memory: 19 * 1024, Passes: 2, Threads: 1}

	encoding = base64.RawStdEncoding.Strict()
)
