package datatest

import "go.mongodb.org/mongo-driver/v2/bson"

var missing = bson.RawValue{Type: bson.TypeNull}

var ranks = map[bson.Type]int{
	bson.TypeUndefined:        1,
	bson.TypeNull:             2,
	bson.TypeInt32:            3,
	bson.TypeInt64:            3,
	bson.TypeDouble:           3,
	bson.TypeDecimal128:       3,
	bson.TypeString:           4,
	bson.TypeEmbeddedDocument: 5,
	bson.TypeArray:            6,
	bson.TypeBinary:           7,
	bson.TypeObjectID:         8,
	bson.TypeBoolean:          9,
	bson.TypeDateTime:         10,
	bson.TypeTimestamp:        11,
	bson.TypeRegex:            12,
}
