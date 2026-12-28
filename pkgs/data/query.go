package data

import (
	"math"
	"slices"
)

func Where(conditions ...Condition) Query {
	return Query{Conditions: conditions}
}

func Equal(field string, value any) Condition {
	return Condition{Operator: Equals, Field: field, Value: value}
}

func NotEqual(field string, value any) Condition {
	return Condition{Operator: NotEquals, Field: field, Value: value}
}

func GreaterThan(field string, value any) Condition {
	return Condition{Operator: Greater, Field: field, Value: value}
}

func LessThan(field string, value any) Condition {
	return Condition{Operator: Less, Field: field, Value: value}
}

func In[V any](field string, values ...V) Condition {
	options := make([]any, 0, len(values))
	for _, value := range values {
		options = append(options, value)
	}
	return Condition{Operator: OneOf, Field: field, Value: options}
}

func And(conditions ...Condition) Condition {
	return Condition{Operator: All, Conditions: conditions}
}

func Or(conditions ...Condition) Condition {
	return Condition{Operator: Any, Conditions: conditions}
}

func (query Query) Where(conditions ...Condition) Query {
	query.Conditions = append(slices.Clip(query.Conditions), conditions...)
	return query
}

func (query Query) SortBy(field string) Query {
	query.Orders = append(slices.Clip(query.Orders), Order{Field: field})
	return query
}

func (query Query) SortByDescending(field string) Query {
	query.Orders = append(slices.Clip(query.Orders), Order{Field: field, Descending: true})
	return query
}

func (query Query) Page(number int) Query {
	query.PageNumber = number
	return query
}

func (query Query) PageSize(limit int) Query {
	query.PageLimit = limit
	return query
}

func (query Query) Window() (offset, limit int64) {
	page, size := query.window()
	if int64(page-1) > math.MaxInt64/int64(size) {
		return math.MaxInt64, int64(size)
	}
	return int64(page-1) * int64(size), int64(size)
}

func (query Query) window() (page, size int) {
	size = query.PageLimit
	if size <= 0 {
		size = DefaultPageSize
	}
	return max(query.PageNumber, 1), size
}
