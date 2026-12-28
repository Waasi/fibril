package data

import "reflect"

var (
	Validator = newValidator()

	ErrInvalidID error = invalidID{}

	idType      = reflect.TypeFor[ID]()
	decimalType = reflect.TypeFor[Decimal]()
	recordType  = reflect.TypeFor[Record]()
)
