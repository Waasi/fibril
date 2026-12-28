package forms

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/waasi/fibril/pkgs/data"
)

type directory struct {
	data.Store[order]
	records []order
}

func (store directory) Find(_ context.Context, query data.Query) (data.Page[order], error) {
	found := store.records
	for _, condition := range query.Conditions {
		wanted := condition.Value.([]any)
		if slices.Contains(wanted, any(data.ID("broken"))) {
			return data.Page[order]{}, data.ErrInvalidID
		}
		found = slices.DeleteFunc(slices.Clone(found), func(record order) bool { return !slices.Contains(wanted, any(record.ID)) })
	}
	return data.NewPage(found[:min(len(found), query.PageLimit)], int64(len(found)), query), nil
}

func directoryOf(count int) directory {
	var store directory
	for number := range count {
		store.records = append(store.records, order{Record: data.Record{ID: data.ID(fmt.Sprint(number))}, Title: fmt.Sprintf("Order %d", number)})
	}
	return store
}

func TestOptionsSayWhenRecordsAreMissing(t *testing.T) {
	last := data.ID(fmt.Sprint(MaximumOptions))
	for name, test := range map[string]struct {
		records int
		chosen  []data.ID
		count   int
		hasMore bool
	}{
		"all fit":              {MaximumOptions, []data.ID{"gone"}, MaximumOptions, false},
		"too many":             {MaximumOptions + 1, nil, MaximumOptions, true},
		"chosen is listed":     {MaximumOptions + 1, []data.ID{"3"}, MaximumOptions, true},
		"chosen is not listed": {MaximumOptions + 1, []data.ID{"3", last, "gone"}, MaximumOptions + 1, true},
		"chosen is invalid":    {MaximumOptions + 1, []data.ID{"broken"}, MaximumOptions, true},
	} {
		choices, err := Options(t.Context(), directoryOf(test.records), "title", func(document order) string { return document.Title }, test.chosen)
		if err != nil || len(choices.Options) != test.count || choices.HasMore != test.hasMore {
			t.Errorf("%s: %d options, more: %t, %v", name, len(choices.Options), choices.HasMore, err)
			continue
		}
		if added := choices.Options[test.count-1]; test.count > MaximumOptions && added != (Option{Value: last.String(), Label: "Order " + last.String()}) {
			t.Errorf("%s: added %v", name, added)
		}
	}
}
