package documents

import (
	"reflect"

	"github.com/waasi/fibril/pkgs/data"
)

var (
	Registry = newRegistry()

	idType      = reflect.TypeFor[data.ID]()
	decimalType = reflect.TypeFor[data.Decimal]()
)
