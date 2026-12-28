package documents

import "go.mongodb.org/mongo-driver/v2/bson"

func newRegistry() *bson.Registry {
	created := bson.NewRegistry()
	created.RegisterTypeEncoder(idType, bson.ValueEncoderFunc(encodeID))
	created.RegisterTypeDecoder(idType, bson.ValueDecoderFunc(decodeID))
	created.RegisterTypeEncoder(decimalType, bson.ValueEncoderFunc(encodeDecimal))
	created.RegisterTypeDecoder(decimalType, bson.ValueDecoderFunc(decodeDecimal))
	created.RegisterTypeMapEntry(bson.TypeObjectID, idType)
	created.RegisterTypeMapEntry(bson.TypeDecimal128, decimalType)
	return created
}
