package data

const (
	Equals Operator = iota
	NotEquals
	Greater
	Less
	OneOf
	All
	Any
)

const (
	DefaultPageSize = 25

	timestampPrecision  = 1_000_000
	maximumExponent     = 6144
	maximumDecimalInput = 256
)
