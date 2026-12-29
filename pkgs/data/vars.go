package data

import (
	"reflect"

	"github.com/waasi/fibril/pkgs/models"
)

var (
	Validator = newValidator()

	ErrNotFound        = models.ErrNotFound
	ErrDuplicate       = models.ErrDuplicate
	ErrInvalidID error = invalidID{}

	idType      = reflect.TypeFor[ID]()
	decimalType = reflect.TypeFor[Decimal]()
	recordType  = reflect.TypeFor[Record]()
)
