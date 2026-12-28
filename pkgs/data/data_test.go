package data

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

type line struct {
	Quantity int `json:"quantity" validate:"required,gt=0"`
}

type invoice struct {
	Record
	Title     string   `json:"title" validate:"required,max=5"`
	Total     Decimal  `json:"total" validate:"gt=0"`
	CompanyID ID       `json:"companyId" validate:"required"`
	Discount  *Decimal `json:"discount" validate:"omitempty,lt=1"`
	Lines     []line   `json:"lines" validate:"min=1,dive"`
	Hidden    string   `json:"-"`
}

func mustDecimal(t *testing.T, text string) Decimal {
	t.Helper()
	parsed, err := ParseDecimal(text)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestDecimalKeepsItsPrecision(t *testing.T) {
	for _, text := range []string{"0", "10.50", "-0.10", "1200", "123456789012345678901234.5678901234"} {
		if got := mustDecimal(t, text).String(); got != text {
			t.Errorf("%s became %s", text, got)
		}
	}
	content, err := json.Marshal(map[string]Decimal{"total": mustDecimal(t, "10.50")})
	if err != nil || string(content) != `{"total":"10.50"}` {
		t.Errorf("JSON: %s, %v", content, err)
	}
	for _, source := range []string{`"10.50"`, `10.50`} {
		var parsed Decimal
		if err := json.Unmarshal([]byte(source), &parsed); err != nil || parsed.String() != "10.50" {
			t.Errorf("%s became %s, %v", source, parsed, err)
		}
	}
	document, err := xml.Marshal(struct {
		XMLName xml.Name `xml:"invoice"`
		Total   Decimal  `xml:"total"`
	}{Total: mustDecimal(t, "1.20")})
	if err != nil || string(document) != "<invoice><total>1.20</total></invoice>" {
		t.Errorf("XML: %s, %v", document, err)
	}
}

func TestDecimalRejectsUnusableInput(t *testing.T) {
	for _, text := range []string{"", "ten", "1e1000000000", "1e-1000000000", strings.Repeat("9", 300)} {
		if _, err := ParseDecimal(text); !errors.Is(err, ErrInvalidDecimal) {
			t.Errorf("%.20s: got %v", text, err)
		}
	}
}

func TestQueriesDoNotShareState(t *testing.T) {
	base := Where(Equal("a", 1)).SortBy("a")
	first, second := base.Where(Equal("b", 2)).SortBy("b"), base.Where(Equal("c", 3)).SortByDescending("c")
	if first.Conditions[1].Field != "b" || second.Conditions[1].Field != "c" || first.Orders[1].Field != "b" || !second.Orders[1].Descending {
		t.Errorf("queries built from one base changed each other: %+v %+v", first, second)
	}
	if got := In("status", "open", "paid").Value; !reflect.DeepEqual(got, []any{"open", "paid"}) {
		t.Errorf("In holds %v", got)
	}
}

func TestPagesReportWhatFollows(t *testing.T) {
	tests := []struct {
		query   Query
		total   int64
		offset  int64
		page    int
		size    int
		hasMore bool
	}{
		{Query{}, 0, 0, 1, DefaultPageSize, false},
		{Query{}, 26, 0, 1, DefaultPageSize, true},
		{Query{}.Page(-3).PageSize(-1), 25, 0, 1, DefaultPageSize, false},
		{Query{}.Page(3).PageSize(10), 30, 20, 3, 10, false},
		{Query{}.Page(2).PageSize(10), 30, 10, 2, 10, true},
		{Query{}.Page(math.MaxInt).PageSize(100), 30, math.MaxInt64, math.MaxInt, 100, false},
	}
	for _, test := range tests {
		offset, limit := test.query.Window()
		page := NewPage[int](nil, test.total, test.query)
		if offset != test.offset || limit != int64(test.size) || page.Page != test.page || page.PageSize != test.size || page.HasMore != test.hasMore {
			t.Errorf("%+v of %d: offset %d, limit %d, page %+v", test.query, test.total, offset, limit, page)
		}
	}
	content, err := json.Marshal(NewPage[int](nil, 0, Query{}))
	if err != nil || string(content) != `{"items":[],"total":0,"page":1,"pageSize":25,"hasMore":false}` {
		t.Errorf("JSON: %s, %v", content, err)
	}
}

func TestValidationErrorsBecomeFieldErrors(t *testing.T) {
	discount := mustDecimal(t, "1.5")
	err := Validate(invoice{Title: "too long", Discount: &discount, Lines: []line{{Quantity: 1}, {}}})
	got, ok := FieldErrorsOf(fmt.Errorf("create: %w", err))
	want := FieldErrors{
		"title":             "Title must be at most 5 characters long.",
		"total":             "Total must be more than 0.",
		"companyId":         "Company is required.",
		"discount":          "Discount must be less than 1.",
		"lines[1].quantity": "Quantity is required and can't be 0.",
	}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if fields, ok := FieldErrorsOf(ErrNotFound); ok {
		t.Errorf("ErrNotFound became %v", fields)
	}
	if err := Validate(invoice{Title: "ok", Total: mustDecimal(t, "0.01"), CompanyID: "1", Lines: []line{{1}}}); err != nil {
		t.Error(err)
	}
}

func TestEmptyRequiredListsAreMissing(t *testing.T) {
	type basket struct {
		Tags  []string       `json:"tags" validate:"required,min=1"`
		Extra map[string]any `json:"extra" validate:"required,min=1"`
		Pairs []string       `json:"pairs" validate:"omitempty,min=2"`
	}
	problems, _ := FieldErrorsOf(Validate(basket{Tags: []string{}, Extra: map[string]any{}, Pairs: []string{"a"}}))
	want := FieldErrors{"tags": "Tags is required.", "extra": "Extra is required.", "pairs": "Pairs must be at least 2 items long."}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("got %v", problems)
	}
}

func TestRefusedValuesNameTheirFields(t *testing.T) {
	type place struct {
		OwnerID ID `json:"ownerId"`
	}
	type shared struct {
		TokenID ID `json:"tokenId"`
	}
	type basket struct {
		Record
		shared
		Watchers []ID     `json:"watcherIds"`
		Price    *Decimal `json:"price"`
		Missing  *Decimal `json:"missing"`
		Rows     []place  `json:"rows"`
		Skipped  ID       `json:"skipped" bson:"-"`
		Hidden   ID       `json:"-"`
	}
	refuse := func(value any) error {
		if id, ok := value.(ID); ok && id == "bad" {
			return fmt.Errorf("%q is %w", id, ErrInvalidID)
		}
		if _, ok := value.(Decimal); ok {
			return fmt.Errorf("%w: 1.5 is too long", ErrInvalidDecimal)
		}
		return nil
	}
	document := basket{Record: Record{ID: "bad"}, Watchers: []ID{"good", "bad"}, Price: &Decimal{}, Rows: []place{{"good"}, {"bad"}}, Skipped: "bad", Hidden: "bad"}
	err := CheckValues(document, refuse)
	problems, ok := FieldErrorsOf(fmt.Errorf("create: %w", err))
	want := FieldErrors{
		"watcherIds[1]": `Watchers: "bad" is not a valid ID.`, "price": "Price: 1.5 is too long.",
		"rows[1].ownerId": `Owner: "bad" is not a valid ID.`, "Hidden": `Hidden: "bad" is not a valid ID.`,
	}
	if !ok || !reflect.DeepEqual(problems, want) {
		t.Errorf("got %v\nwant %v", problems, want)
	}
	if !errors.Is(err, ErrInvalidID) || !errors.Is(err, ErrInvalidDecimal) {
		t.Errorf("the causes were lost: %v", err)
	}
	if err := CheckValues(basket{}, refuse); err != nil {
		t.Errorf("an empty document was refused: %v", err)
	}
}

func TestTimestampsSurviveStorage(t *testing.T) {
	var record Record
	created := time.Date(2026, 12, 28, 1, 2, 3, 456_789_123, time.FixedZone("AST", -4*60*60))
	record.StampCreated(created)
	record.StampUpdated(created.Add(time.Hour))
	if want := time.Date(2026, 12, 28, 5, 2, 3, 456_000_000, time.UTC); record.CreatedAt != want || record.UpdatedAt != want.Add(time.Hour) {
		t.Errorf("got %+v", record)
	}
}

func TestInvalidIDsAreNotFound(t *testing.T) {
	if !errors.Is(ErrInvalidID, ErrNotFound) {
		t.Error("handlers that check ErrNotFound would answer 500 for a malformed id")
	}
}

func TestValuesTheDatabaseRefusesAreExplained(t *testing.T) {
	for _, refused := range []error{fmt.Errorf("%q is %w", "nope", ErrInvalidID), fmt.Errorf("%w: too long", ErrInvalidDecimal)} {
		if fields, ok := FieldErrorsOf(refused); !ok || !strings.Contains(fields[""], refused.Error()) {
			t.Errorf("%v: got %v", refused, fields)
		}
	}
	if !errors.Is(ErrInvalidID, ErrNotFound) {
		t.Error("an invalid ID finds nothing, so it must count as not found")
	}
	if _, ok := FieldErrorsOf(ErrNotFound); ok {
		t.Error("not found is not a field error")
	}
}
