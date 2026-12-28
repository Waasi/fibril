package data

import "github.com/shopspring/decimal"

func NewDecimal(value decimal.Decimal) Decimal {
	return Decimal{value}
}

func NewPage[T any](items []T, total int64, query Query) Page[T] {
	if items == nil {
		items = []T{}
	}
	page, size := query.window()
	offset, _ := query.Window()
	return Page[T]{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: size,
		HasMore:  total-offset > int64(size),
	}
}
