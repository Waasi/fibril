package mongo

import (
	"reflect"

	"github.com/waasi/fibril/pkgs/data"
)

var (
	idType      = reflect.TypeFor[data.ID]()
	decimalType = reflect.TypeFor[data.Decimal]()
	registry    = newRegistry()
)
