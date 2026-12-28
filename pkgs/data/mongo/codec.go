package mongo

import (
	"fmt"
	"math/big"
	"reflect"

	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
)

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

func encodeID(_ bson.EncodeContext, writer bson.ValueWriter, value reflect.Value) error {
	id := data.ID(value.String())
	if id.IsZero() {
		return writer.WriteNull()
	}
	native, err := objectID(id)
	if err != nil {
		return err
	}
	return writer.WriteObjectID(native)
}

func decodeID(_ bson.DecodeContext, reader bson.ValueReader, value reflect.Value) error {
	switch reader.Type() {
	case bson.TypeNull:
		value.SetString("")
		return reader.ReadNull()
	case bson.TypeObjectID:
		native, err := reader.ReadObjectID()
		value.SetString(native.Hex())
		return err
	}
	return fmt.Errorf("cannot read %s as an id", reader.Type())
}

func encodeDecimal(_ bson.EncodeContext, writer bson.ValueWriter, value reflect.Value) error {
	native, err := decimal128(value.Interface().(data.Decimal))
	if err != nil {
		return err
	}
	return writer.WriteDecimal128(native)
}

func decodeDecimal(_ bson.DecodeContext, reader bson.ValueReader, value reflect.Value) error {
	coefficient, exponent, err := readNumber(reader)
	if err != nil {
		return err
	}
	value.Set(reflect.ValueOf(data.NewDecimal(decimal.NewFromBigInt(coefficient, int32(exponent)))))
	return nil
}

func readNumber(reader bson.ValueReader) (*big.Int, int, error) {
	switch reader.Type() {
	case bson.TypeNull:
		return new(big.Int), 0, reader.ReadNull()
	case bson.TypeInt32:
		number, err := reader.ReadInt32()
		return big.NewInt(int64(number)), 0, err
	case bson.TypeInt64:
		number, err := reader.ReadInt64()
		return big.NewInt(number), 0, err
	case bson.TypeDecimal128:
		number, err := reader.ReadDecimal128()
		if err != nil {
			return nil, 0, err
		}
		return number.BigInt()
	}
	return nil, 0, fmt.Errorf("cannot read %s as a decimal", reader.Type())
}

func objectID(id data.ID) (bson.ObjectID, error) {
	native, err := bson.ObjectIDFromHex(id.String())
	if err != nil {
		return native, fmt.Errorf("%.40q is %w", id, data.ErrInvalidID)
	}
	return native, nil
}

func decimal128(value data.Decimal) (bson.Decimal128, error) {
	number := value.Value()
	native, ok := bson.ParseDecimal128FromBigInt(number.Coefficient(), int(number.Exponent()))
	if !ok {
		return native, fmt.Errorf("%w: %s has more digits than MongoDB can store", data.ErrInvalidDecimal, number)
	}
	return native, nil
}

func validate(document any) error {
	if err := data.Validate(document); err != nil {
		return err
	}
	return data.CheckValues(document, checkValue)
}

func checkValue(value any) error {
	var err error
	switch known := value.(type) {
	case data.ID:
		if !known.IsZero() {
			_, err = objectID(known)
		}
	case data.Decimal:
		_, err = decimal128(known)
	}
	return err
}
