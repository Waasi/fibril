package documents

import (
	"bytes"
	"fmt"
	"math/big"
	"reflect"
	"strings"

	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
)

func Encode(document any) (bson.Raw, error) {
	var content bytes.Buffer
	encoder := bson.NewEncoder(bson.NewDocumentWriter(&content))
	encoder.SetRegistry(Registry)
	err := encoder.Encode(document)
	return content.Bytes(), err
}

func Decode(content bson.Raw, document any) error {
	decoder := bson.NewDecoder(bson.NewDocumentReader(bytes.NewReader(content)))
	decoder.SetRegistry(Registry)
	decoder.DefaultDocumentMap()
	return decoder.Decode(document)
}

func FieldName(field string) (string, error) {
	if field == "" || strings.HasPrefix(field, "$") || strings.Contains(field, "\x00") {
		return "", fmt.Errorf("%w: %q", data.ErrInvalidField, field)
	}
	if field == "id" {
		return IDField, nil
	}
	return field, nil
}

func encodeID(_ bson.EncodeContext, writer bson.ValueWriter, value reflect.Value) error {
	id := data.ID(value.String())
	if id.IsZero() {
		return writer.WriteNull()
	}
	native, err := ObjectID(id)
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

func ObjectID(id data.ID) (bson.ObjectID, error) {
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

func Validate(document any) error {
	err := data.Validate(document)
	if err == nil {
		err = data.CheckValues(document, checkValue)
	}
	if err != nil {
		return refusal{err}
	}
	return nil
}

func checkValue(value any) error {
	var err error
	switch known := value.(type) {
	case data.ID:
		if !known.IsZero() {
			_, err = ObjectID(known)
		}
	case data.Decimal:
		_, err = decimal128(known)
	}
	return err
}
