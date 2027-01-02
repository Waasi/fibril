package schema

import "regexp"

var identifier = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)

var scalars = map[string]scalar{
	"string": {String, "string"}, "text": {Text, "string"},
	"int": {Integer, "int"}, "integer": {Integer, "int"}, "int32": {Integer, "int32"}, "int64": {Integer, "int64"},
	"float": {Float, "float64"}, "float64": {Float, "float64"}, "decimal": {Number, "data.Decimal"},
	"bool": {Boolean, "bool"}, "boolean": {Boolean, "bool"},
	"time": {Time, "time.Time"}, "datetime": {Time, "time.Time"},
	"id": {ID, "data.ID"}, "objectid": {ID, "data.ID"},
	"map": {Map, "map[string]any"}, "json": {Map, "map[string]any"}, "any": {Any, "any"},
	"image": {File, "data.File"}, "audio": {File, "data.File"}, "video": {File, "data.File"}, "file": {File, "data.File"},
}

var referenceNames = map[string]bool{"ref": true, "references": true, "belongs_to": true}

var recordNames = map[string]bool{
	"ID": true, "CreatedAt": true, "UpdatedAt": true, "Record": true, "Base": true, "StampCreated": true, "StampUpdated": true,
}

var reservedPackages = map[string]bool{
	"components": true, "context": true, "conventions": true, "data": true, "deps": true, "errors": true, "forms": true, "models": true, "mongo": true, "strings": true, "types": true, "views": true,
}

var fileTypes = map[string]importedType{
	`"github.com/waasi/fibril/pkgs/data"`:   {"data", "File"},
	`"github.com/waasi/fibril/pkgs/models"`: {"models", "StoredFile"},
}
