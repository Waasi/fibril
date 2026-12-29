package storetest

import (
	"time"

	"github.com/waasi/fibril/pkgs/data"
)

const (
	company data.ID = "65a000000000000000000001"
	unknown data.ID = "65a0000000000000000000ff"
	ada     data.ID = "65a00000000000000000000a"
	grace   data.ID = "65a00000000000000000000b"

	briefly          = 20 * time.Millisecond
	minimumIDLength  = 26
	simultaneous     = 20
	revocationRounds = 50
)
