package password

import (
	"encoding/base64"

	"github.com/go-playground/validator/v10"
)

var (
	DefaultCost = Cost{Memory: 19 * 1024, Passes: 2, Threads: 1}

	encoding = base64.RawStdEncoding.Strict()
	validate = validator.New()
)
