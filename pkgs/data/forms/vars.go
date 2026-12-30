package forms

import (
	"reflect"
	"regexp"
	"time"

	"github.com/waasi/fibril/pkgs/data"
)

var (
	recordType  = reflect.TypeFor[data.Record]()
	decimalType = reflect.TypeFor[data.Decimal]()
	timeType    = reflect.TypeFor[time.Time]()
	fileType    = reflect.TypeFor[data.File]()

	sentFileFields = map[string]bool{"key": true, "name": true}

	listItem       = regexp.MustCompile(`^([^\[]*)\[(\d{1,9})\](.*)$`)
	listIndex      = regexp.MustCompile(`\[\d+\]`)
	listItemSuffix = regexp.MustCompile(`\[\d+\]$`)
	timeLayouts    = []string{shortInputLayout, timeInputLayout, time.RFC3339Nano}
)
