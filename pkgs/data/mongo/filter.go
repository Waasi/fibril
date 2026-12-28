package mongo

import (
	"fmt"
	"slices"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
)

func filterOf(query data.Query) (bson.D, error) {
	if len(query.Conditions) == 0 {
		return bson.D{}, nil
	}
	return translate(data.And(query.Conditions...))
}

func translate(condition data.Condition) (bson.D, error) {
	switch condition.Operator {
	case data.Equals:
		return compare(condition, "$eq")
	case data.NotEquals:
		return compare(condition, "$ne")
	case data.Greater:
		return compare(condition, "$gt")
	case data.Less:
		return compare(condition, "$lt")
	case data.OneOf:
		return compare(condition, "$in")
	case data.All:
		return combine(condition, "$and", bson.D{})
	case data.Any:
		return combine(condition, "$or", bson.D{{Key: idField, Value: bson.D{{Key: "$in", Value: bson.A{}}}}})
	}
	return nil, fmt.Errorf("unknown query operator %d", condition.Operator)
}

func compare(condition data.Condition, operator string) (bson.D, error) {
	field, err := fieldName(condition.Field)
	return bson.D{{Key: field, Value: bson.D{{Key: operator, Value: condition.Value}}}}, err
}

func combine(condition data.Condition, operator string, empty bson.D) (bson.D, error) {
	if len(condition.Conditions) == 0 {
		return empty, nil
	}
	parts := make(bson.A, 0, len(condition.Conditions))
	for _, part := range condition.Conditions {
		translated, err := translate(part)
		if err != nil {
			return nil, err
		}
		parts = append(parts, translated)
	}
	return bson.D{{Key: operator, Value: parts}}, nil
}

func sortOf(query data.Query) (bson.D, error) {
	sort := bson.D{}
	seen := map[string]bool{}
	tieBreaker := data.Order{Field: "id"}
	if count := len(query.Orders); count > 0 {
		tieBreaker.Descending = query.Orders[count-1].Descending
	}
	for _, order := range append(slices.Clone(query.Orders), tieBreaker) {
		field, err := fieldName(order.Field)
		if err != nil {
			return nil, err
		}
		if seen[field] {
			continue
		}
		seen[field] = true
		direction := 1
		if order.Descending {
			direction = -1
		}
		sort = append(sort, bson.E{Key: field, Value: direction})
	}
	return sort, nil
}

func fieldName(field string) (string, error) {
	if field == "" || strings.HasPrefix(field, "$") || strings.Contains(field, "\x00") {
		return "", fmt.Errorf("%w: %q", data.ErrInvalidField, field)
	}
	if field == "id" {
		return idField, nil
	}
	return field, nil
}
