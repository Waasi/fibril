package mongo

import (
	"reflect"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
)

var (
	hostPattern = regexp.MustCompile(`^(?:[\w.%-]+|\[[\w:.%]+\])(?::\d+)?$`)

	bytesType   = reflect.TypeFor[[]byte]()
	decimalType = reflect.TypeFor[data.Decimal]()
	encoderType = reflect.TypeFor[bson.ValueMarshaler]()
	idType      = reflect.TypeFor[data.ID]()
	timeType    = reflect.TypeFor[time.Time]()
)
