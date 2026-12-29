package mongo

import (
	"encoding/json"
	"reflect"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
)

var (
	hostPattern = regexp.MustCompile(`^(?:[\w.%-]+|\[[\w:.%]+\])(?::\d+)?$`)

	dateType       = reflect.TypeFor[bson.DateTime]()
	decimalType    = reflect.TypeFor[data.Decimal]()
	encoderType    = reflect.TypeFor[bson.ValueMarshaler]()
	idType         = reflect.TypeFor[data.ID]()
	numberTextType = reflect.TypeFor[json.Number]()
	timeType       = reflect.TypeFor[time.Time]()

	storedTypes = bson.A{"string", "objectId", "int", "long", "double", "decimal", "date", "bool", "binData", "object"}
)
