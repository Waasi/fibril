package forms

import (
	"errors"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
)

type option struct {
	Name string `json:"name" validate:"required"`
}

type line struct {
	ProductID data.ID  `json:"productId"`
	Quantity  int      `json:"quantity" validate:"required"`
	Gift      bool     `json:"gift"`
	Options   []option `json:"options" validate:"omitempty,dive"`
}

type address struct {
	Street string  `json:"street" validate:"required"`
	Zip    *string `json:"zip"`
}

type order struct {
	data.Record
	Title     string         `json:"title" validate:"required"`
	Notes     *string        `json:"notes"`
	Small     int32          `json:"small"`
	Rate      float64        `json:"rate"`
	Price     data.Decimal   `json:"price"`
	Active    bool           `json:"active"`
	Approved  *bool          `json:"approved"`
	DueAt     time.Time      `json:"dueAt"`
	PaidAt    *time.Time     `json:"paidAt"`
	CompanyID data.ID        `json:"companyId"`
	Watchers  []data.ID      `json:"watcherIds"`
	Extra     map[string]any `json:"extra"`
	Payload   any            `json:"payload"`
	Tags      []string       `json:"tags"`
	Scores    []int          `json:"scores"`
	Address   address        `json:"address"`
	Billing   *address       `json:"billing"`
	Lines     []line         `json:"lines" validate:"omitempty,dive"`
	Secret    string         `json:"-"`
	Internal  string         `json:"internal"`
}

func valid(t *testing.T) order {
	t.Helper()
	price, err := data.ParseDecimal("10.50")
	if err != nil {
		t.Fatal(err)
	}
	approved, notes := false, "two\nlines"
	return order{
		Record: data.Record{ID: "a1"},
		Title:  "March", Notes: &notes, Small: 7, Rate: 0.25, Price: price, Active: true, Approved: &approved,
		DueAt: time.Date(2026, 1, 2, 15, 4, 0, 0, time.UTC), CompanyID: "c1", Watchers: []data.ID{"w1", "w2"},
		Extra: map[string]any{"a": []any{"b"}}, Payload: "text", Tags: []string{"x", "y"}, Scores: []int{1, 2},
		Address: address{Street: "Main"}, Lines: []line{{ProductID: "p1", Quantity: 2, Gift: true, Options: []option{{"red"}, {"big"}}}, {Quantity: 1}},
		Secret: "hidden", Internal: "kept",
	}
}

func submit(t *testing.T, form url.Values, current order) (order, State) {
	t.Helper()
	document, state, err := Parse(formMediaType+"; charset=utf-8", []byte(form.Encode()), current)
	if err != nil {
		t.Fatal(err)
	}
	return document, state
}

func TestFilledFormsRoundTrip(t *testing.T) {
	document := valid(t)
	filled := url.Values(Fill(document).values.texts)
	received, state := submit(t, filled, document)
	if !state.IsValid() || !reflect.DeepEqual(received, document) {
		t.Errorf("unchanged: %v\n got %+v\nwant %+v", state.Errors(), received, document)
	}
	created, state := submit(t, filled, order{})
	document.Record, document.Secret = data.Record{}, ""
	if !state.IsValid() || !reflect.DeepEqual(created, document) {
		t.Errorf("new: %v\n got %+v\nwant %+v", state.Errors(), created, document)
	}
}

func TestOnlySubmittedFieldsChange(t *testing.T) {
	document := valid(t)
	received, state := submit(t, url.Values{
		"title": {"April"}, "active": {"false"}, "tags": {"", "z", ""}, "lines": {""}, "notes": {""},
		"id": {"stolen"}, "createdAt": {"2020-01-01T00:00"}, "Secret": {"stolen"}, "address.zip": {"123"}, "address.street": {"Main"},
	}, document)
	if !state.IsValid() {
		t.Fatal(state.Errors())
	}
	want := document
	zip := "123"
	want.Title, want.Active, want.Tags, want.Lines, want.Notes, want.Address.Zip = "April", false, []string{"z"}, nil, nil, &zip
	if !reflect.DeepEqual(received, want) {
		t.Errorf("\n got %+v\nwant %+v", received, want)
	}
}

func TestCheckboxesUseTheLastValue(t *testing.T) {
	if received, _ := submit(t, url.Values{"active": {"false", "true"}}, order{}); !received.Active {
		t.Error("a checked box was read as false")
	}
}

func TestRowsAreRenumberedAndBlankOnesDropped(t *testing.T) {
	received, state := submit(t, url.Values{
		"title": {"x"}, "address.street": {"y"}, "lines": {""},
		"lines[10].quantity": {"abc"}, "lines[2].quantity": {"5"}, "lines[2].gift": {"false"}, "lines[7].quantity": {""}, "lines[7].gift": {"false"},
		"lines[10].options[4].name": {"b"}, "lines[10].options[3].name": {"a"}, "lines[*0].quantity": {"9"}, "billing.street": {""}, "billing.zip": {""},
	}, order{})
	if len(received.Lines) != 2 || received.Lines[0].Quantity != 5 || !reflect.DeepEqual(received.Lines[1].Options, []option{{"a"}, {"b"}}) || received.Billing != nil {
		t.Errorf("got %+v", received)
	}
	if state.Count("lines") != 2 || state.Count("lines[1].options") != 2 || state.Value("lines[1].quantity") != "abc" {
		t.Errorf("state lost what was entered: %+v", state)
	}
	if want := (data.FieldErrors{"lines[1].quantity": "Quantity must be a whole number."}); !reflect.DeepEqual(state.Errors(), want) {
		t.Errorf("got %v, want %v", state.Errors(), want)
	}
}

func TestInvalidInputIsExplained(t *testing.T) {
	for name, test := range map[string]struct{ text, message string }{
		"title":          {"", "Title is required."},
		"small":          {"99999999999", "Small is out of range."},
		"rate":           {"NaN", "Rate must be a number."},
		"price":          {"1,5", "Price must be a number."},
		"active":         {"maybe", "Active must be true or false."},
		"dueAt":          {"tomorrow", "Due at must be a date and time."},
		"paidAt":         {"x", "Paid at must be a date and time."},
		"extra":          {"[1]", "Extra must be a JSON object."},
		"payload":        {"{", "Payload must be valid JSON."},
		"scores":         {"one", "Scores must be a whole number."},
		"billing.zip":    {"1", ""},
		"billing.street": {"", "Street is required."},
	} {
		form := url.Values{"title": {"x"}, "address.street": {"y"}, "billing.zip": {"1"}, "billing.street": {"z"}}
		form.Set(name, test.text)
		_, state := submit(t, form, order{})
		if state.Error(name) != test.message || state.Value(name) != test.text {
			t.Errorf("%s: got %q with value %q", name, state.Error(name), state.Value(name))
		}
		if test.message != "" && (len(state.Problems()) != 1 || state.Problems()[0] != Problem{name, test.message}) {
			t.Errorf("%s: problems %v", name, state.Problems())
		}
	}
}

func TestJSONBodies(t *testing.T) {
	document := valid(t)
	received, state, err := Parse(jsonMediaType, []byte(`{"id":"stolen","title":"April","lines":[{"quantity":4}],"extra":{"new":1}}`), document)
	want := document
	want.Title, want.Lines, want.Extra = "April", []line{{Quantity: 4}}, map[string]any{"new": float64(1)}
	if err != nil || !state.IsValid() || !reflect.DeepEqual(received, want) {
		t.Errorf("%v %v\n got %+v\nwant %+v", err, state.Errors(), received, want)
	}
	if _, state, err := Parse(jsonMediaType, []byte(`{"lines":[{"quantity":"four"}]}`), document); err != nil || state.IsValid() {
		t.Errorf("wrong type: %v, %v", state.Errors(), err)
	}
	for body, wanted := range map[string]error{"": ErrMalformed, "[]": ErrMalformed, `{"title":`: ErrMalformed} {
		if _, _, err := Parse(jsonMediaType, []byte(body), document); !errors.Is(err, wanted) {
			t.Errorf("%q: got %v", body, err)
		}
	}
	for _, mediaType := range []string{"", "text/plain", "multipart/form-data; boundary=x"} {
		if _, _, err := Parse(mediaType, []byte(`{"title":"x"}`), document); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%q: got %v", mediaType, err)
		}
	}
}

func TestHostileFormsStayCheap(t *testing.T) {
	form := url.Values{"title": {"x"}, "address.street": {"y"}, "a" + strings.Repeat("[0]", 100_000): {"deep"}}
	for index := range 9_000 {
		form.Set("lines["+strconv.Itoa(index*1000)+"].quantity", "1")
	}
	for _, name := range []string{"lines[9999999999].quantity", "lines[+999999999].quantity", "lines[-1].quantity", "lines[1].options[9999999999].name", "lines[0]].quantity", "lines[1", "[9999999999]"} {
		form.Set(name, "1")
	}
	start := time.Now()
	if received, state := submit(t, form, order{}); !state.IsValid() || len(received.Lines) != 9_000 {
		t.Errorf("%d lines, %v", len(received.Lines), state.Errors())
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("took %s", elapsed)
	}
}

func TestRowsNeverOutnumberWhatWasSubmitted(t *testing.T) {
	for _, name := range []string{"lines[9999999999].quantity", "lines[+999999999].quantity", "lines[0].options[9999999999].name", "lines[0].options[+99].name", "lines[99999999999999999999].quantity"} {
		for list, count := range countItems(compact(map[string][]string{name: {"1"}, "title": {"x"}})) {
			if count > 1 {
				t.Errorf("%s: %d rows in %s", name, count, list)
			}
		}
	}
}

func TestJSONRowsAreLimited(t *testing.T) {
	rows := func(count int) []byte {
		return []byte(`{"title":"x","address":{"street":"y"},"lines":[` + strings.TrimSuffix(strings.Repeat(`{"quantity":1},`, count), ",") + `]}`)
	}
	if received, state, err := Parse(jsonMediaType, rows(maximumRows), order{}); err != nil || !state.IsValid() || len(received.Lines) != maximumRows {
		t.Errorf("the limit: %d lines, %v", len(received.Lines), err)
	}
	if _, _, err := Parse(jsonMediaType, rows(maximumRows+1), order{}); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("over the limit: %v", err)
	}
}

func TestWrongJSONTypesDoNotHideOtherFields(t *testing.T) {
	body := `{"title":"March","small":"three","dueAt":"soon","price":"x","lines":[{"quantity":"four"}],"address":{"street":"y"}}`
	received, state, err := Parse(jsonMediaType, []byte(body), order{})
	if err != nil || received.Title != "March" || received.Address.Street != "y" || state.Value("title") != "March" {
		t.Errorf("lost what was sent: %+v, %v", received, err)
	}
	if len(state.Errors()) != 4 || state.Error("small") != "Small has the wrong type." || state.Error("dueAt") != "Due at has the wrong type." || state.Error("price") == "" {
		t.Errorf("got %v", state.Errors())
	}
}

func TestText(t *testing.T) {
	document := valid(t)
	var missing *string
	for _, test := range []struct {
		value any
		want  string
	}{
		{"x", "x"}, {"", "—"}, {missing, "—"}, {nil, "—"}, {document.Notes, "two\nlines"}, {true, "Yes"}, {document.Approved, "No"},
		{document.DueAt, "2 Jan 2026, 15:04 UTC"}, {time.Time{}, "—"}, {document.Price, "10.50"}, {1e21, "1000000000000000000000"}, {0, "0"},
		{map[string]any{"a": 1}, "{\n  \"a\": 1\n}"}, {map[string]any(nil), "—"}, {data.ID(""), "—"},
	} {
		if got := Text(test.value); got != test.want {
			t.Errorf("%v: got %q, want %q", test.value, got, test.want)
		}
	}
	names := map[data.ID]string{"w1": "Ada"}
	if got := Texts(Named(names, document.Watchers)); !reflect.DeepEqual(got, []string{"Ada", "w2"}) {
		t.Errorf("got %v", got)
	}
	if got := References([]order{document, {}}, "companyId", "lines.productId", "watcherIds"); !reflect.DeepEqual(got, []data.ID{"c1", "p1", "w1", "w2"}) {
		t.Errorf("got %v", got)
	}
}
