package forms

import (
	"errors"
	"fmt"
)

var (
	ErrUnsupported = errors.New("send a form or JSON")
	ErrMalformed   = errors.New("the request body can't be read")
	ErrTooManyRows = fmt.Errorf("the request has more than %d rows and list values", maximumRows)

	errNotWhole    = errors.New("must be a whole number")
	errNotNumber   = errors.New("must be a number")
	errOutOfRange  = errors.New("is out of range")
	errNotTime     = errors.New("must be a date and time")
	errNotBool     = errors.New("must be true or false")
	errNotJSON     = errors.New("must be valid JSON")
	errNotObject   = errors.New("must be a JSON object")
	errTooDeep     = fmt.Errorf("has more than %d levels of nesting", maximumDepth)
	errUnsupported = errors.New("can't be set from a form")
)
