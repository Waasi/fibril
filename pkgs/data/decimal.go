package data

import (
	"bytes"
	"fmt"

	"github.com/shopspring/decimal"
)

func ParseDecimal(text string) (Decimal, error) {
	if len(text) > maximumDecimalInput {
		return Decimal{}, fmt.Errorf("%w: more than %d characters", ErrInvalidDecimal, maximumDecimalInput)
	}
	value, err := decimal.NewFromString(text)
	if err != nil {
		return Decimal{}, fmt.Errorf("%w: %q", ErrInvalidDecimal, text)
	}
	if exponent := value.Exponent(); exponent > maximumExponent || exponent < -maximumExponent {
		return Decimal{}, fmt.Errorf("%w: %q is out of range", ErrInvalidDecimal, text)
	}
	return Decimal{value}, nil
}

func (number Decimal) Value() decimal.Decimal {
	return number.value
}

func (number Decimal) IsZero() bool {
	return number.value.IsZero()
}

func (number Decimal) Equal(other Decimal) bool {
	return number.value.Equal(other.value)
}

func (number Decimal) String() string {
	return number.value.StringFixed(max(-number.value.Exponent(), 0))
}

func (number Decimal) MarshalText() ([]byte, error) {
	return []byte(number.String()), nil
}

func (number *Decimal) UnmarshalText(text []byte) error {
	parsed, err := ParseDecimal(string(text))
	if err != nil {
		return err
	}
	*number = parsed
	return nil
}

func (number *Decimal) UnmarshalJSON(content []byte) error {
	if bytes.Equal(content, []byte("null")) {
		return nil
	}
	return number.UnmarshalText(bytes.Trim(content, `"`))
}
