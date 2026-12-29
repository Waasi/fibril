package forms

import (
	"errors"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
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

func TestPartsOfAGroupKeepTheRest(t *testing.T) {
	type visit struct {
		Place    string `json:"place"`
		Verified bool   `json:"verified"`
		Inner    struct {
			Note  string `json:"note"`
			Count int    `json:"count"`
		} `json:"inner"`
	}
	type trip struct {
		data.Record
		Title string `json:"title"`
		First visit  `json:"first"`
		Last  *visit `json:"last"`
	}
	seen := visit{Place: "Lima", Verified: true}
	seen.Inner.Note, seen.Inner.Count = "old", 3
	last := seen
	stored := trip{Title: "x", First: seen, Last: &last}
	changed := seen
	changed.Place, changed.Inner.Note = "Quito", ""
	want := trip{Title: "x", First: changed, Last: &changed}
	for mediaType, body := range map[string]string{
		formMediaType: "first.place=Quito&first.inner.note=&last.place=Quito&last.inner.note=",
		jsonMediaType: `{"first":{"place":"Quito","inner":{"note":""}},"last":{"place":"Quito","inner":{"note":""}}}`,
	} {
		received, state, err := Parse(mediaType, []byte(body), stored)
		if err != nil || !state.IsValid() || !reflect.DeepEqual(received, want) {
			t.Errorf("%s: %v %v\n got %+v %+v\nwant %+v %+v", mediaType, err, state.Errors(), received, received.Last, want, want.Last)
		}
		if !reflect.DeepEqual(last, seen) {
			t.Fatalf("%s changed the stored document", mediaType)
		}
		if state.Value("first.inner.count") != "3" || state.Value("first.verified") != "true" || state.Value("title") != "x" {
			t.Errorf("%s: the form would show %v", mediaType, state.values.texts)
		}
	}
	cleared := url.Values{"last.place": {""}, "last.verified": {"false"}, "last.inner.note": {""}, "last.inner.count": {""}}
	if received, _, err := Parse(formMediaType, []byte(cleared.Encode()), stored); err != nil || received.Last != nil {
		t.Errorf("a cleared optional group stayed: %+v, %v", received.Last, err)
	}
	if received, _, err := Parse(jsonMediaType, []byte(`{"last":null}`), stored); err != nil || received.Last != nil || received.First != seen {
		t.Errorf("null: %+v, %v", received, err)
	}
	if _, state, err := Parse(jsonMediaType, []byte(`{"last":"x","first":{"inner":{"count":"many"}}}`), stored); err != nil || state.Error("last") == "" || state.Error("first.inner.count") != "Count has the wrong type." {
		t.Errorf("wrong types: %v, %v", state.Errors(), err)
	}
}

func TestIgnoredNamesClearNothing(t *testing.T) {
	document := valid(t)
	if received, _ := submit(t, url.Values{"lines[9999999999].quantity": {"1"}, "tags[x]": {"1"}}, document); !reflect.DeepEqual(received, document) {
		t.Errorf("got %+v", received)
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

func TestAnsweringNoIsNotBlank(t *testing.T) {
	type details struct {
		Agreed *bool `json:"agreed"`
		Shown  bool  `json:"shown"`
	}
	type answer struct {
		Note    *string  `json:"note"`
		Agreed  *bool    `json:"agreed"`
		Shown   bool     `json:"shown"`
		Flags   []bool   `json:"flags"`
		Details *details `json:"details"`
		Replies []answer `json:"replies"`
	}
	type switches struct {
		On bool `json:"on"`
	}
	type survey struct {
		data.Record
		Answers  []answer   `json:"answers"`
		Extra    *details   `json:"extra"`
		Switches []switches `json:"switches"`
	}
	no := false
	stored := survey{
		Answers:  []answer{{Agreed: &no}, {Flags: []bool{false}}, {Details: &details{Agreed: &no}}, {Shown: true, Replies: []answer{{Agreed: &no}}}},
		Extra:    &details{Agreed: &no},
		Switches: []switches{{false}, {true}},
	}
	filled := url.Values(Fill(stored).values.texts)
	for name, current := range map[string]survey{"unchanged": stored, "new": {}} {
		received, _, err := Parse(formMediaType, []byte(filled.Encode()), current)
		if err != nil || !reflect.DeepEqual(received, stored) {
			t.Errorf("%s: %v\n got %+v\nwant %+v", name, err, received, stored)
		}
	}
	blank := url.Values{"answers": {""}, "answers[0].note": {""}, "answers[0].agreed": {""}, "answers[0].shown": {"false"}, "answers[0].details.shown": {"false"}, "answers[0].flags": {""}, "extra.agreed": {""}, "extra.shown": {"false"}}
	if received, _, err := Parse(formMediaType, []byte(blank.Encode()), survey{}); err != nil || received.Answers != nil || received.Extra != nil {
		t.Errorf("blank rows stayed: %+v, %v", received, err)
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

func processorTime(t *testing.T) time.Duration {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

func TestHostileFormsStayCheap(t *testing.T) {
	form := url.Values{"title": {"x"}, "address.street": {"y"}, "a" + strings.Repeat("[0]", 100_000): {"deep"}}
	for index := range maximumRows {
		form.Set("lines["+strconv.Itoa(index*1000)+"].quantity", "1")
	}
	for _, name := range []string{"lines[9999999999].quantity", "lines[+999999999].quantity", "lines[-1].quantity", "lines[1].options[9999999999].name", "lines[0]].quantity", "lines[1", "[9999999999]"} {
		form.Set(name, "1")
	}
	start := processorTime(t)
	if received, state := submit(t, form, order{}); !state.IsValid() || len(received.Lines) != maximumRows {
		t.Errorf("%d lines, %v", len(received.Lines), state.Errors())
	}
	if used := processorTime(t) - start; used > 5*time.Second {
		t.Errorf("used the processor for %s", used)
	}
}

func TestRowsNeverOutnumberWhatWasSubmitted(t *testing.T) {
	for _, name := range []string{"lines[9999999999].quantity", "lines[+999999999].quantity", "lines[0].options[9999999999].name", "lines[0].options[+99].name", "lines[99999999999999999999].quantity"} {
		for list, count := range countItems(newShape(reflect.TypeFor[order]()).compact(map[string][]string{name: {"1"}, "title": {"x"}}, "")) {
			if count > 1 {
				t.Errorf("%s: %d rows in %s", name, count, list)
			}
		}
	}
}

func TestRequestsOverTheLimitAreRefused(t *testing.T) {
	list := func(name string, count int) url.Values {
		return url.Values{"title": {"x"}, "address.street": {"y"}, name: slices.Repeat([]string{"1"}, count)}
	}
	rows := func(count int) url.Values {
		form := list("title", 1)
		for index := range count {
			form.Set(itemName("lines", index)+".quantity", "1")
		}
		return form
	}
	nested := rows(1)
	for index := range maximumRows {
		nested.Set(itemName("lines[0].options", index)+".name", "a")
	}
	for name, test := range map[string]struct {
		mediaType string
		body      []byte
		isRefused bool
	}{
		"list at the limit":      {formMediaType, []byte(list("watcherIds", maximumRows).Encode()), false},
		"list":                   {formMediaType, []byte(list("watcherIds", maximumRows+1).Encode()), true},
		"rows at the limit":      {formMediaType, []byte(rows(maximumRows).Encode()), false},
		"rows":                   {formMediaType, []byte(rows(maximumRows + 1).Encode()), true},
		"nested rows":            {formMediaType, []byte(nested.Encode()), true},
		"JSON list at the limit": {jsonMediaType, []byte(`{"title":"x","address":{"street":"y"},"scores":[1` + strings.Repeat(",1", maximumRows-1) + `]}`), false},
		"JSON list":              {jsonMediaType, []byte(`{"scores":[1` + strings.Repeat(",1", maximumRows) + `]}`), true},
		"JSON lists":             {jsonMediaType, []byte(`{"scores":[1` + strings.Repeat(",1", 600) + `],"tags":["a"` + strings.Repeat(`,"a"`, 600) + `]}`), true},
	} {
		start := processorTime(t)
		_, state, err := Parse(test.mediaType, test.body, order{})
		if errors.Is(err, ErrTooManyRows) != test.isRefused || !test.isRefused && !state.IsValid() {
			t.Errorf("%s: %v, %v", name, err, state.Errors())
		}
		if used := processorTime(t) - start; used > 5*time.Second {
			t.Errorf("%s used the processor for %s", name, used)
		}
	}
	start := processorTime(t)
	for _, body := range []string{strings.Repeat("&watcherIds=x", 300_000), rows(150_000).Encode()} {
		if _, _, err := Parse(formMediaType, []byte(body), order{}); err == nil {
			t.Error("a body full of rows was accepted")
		}
	}
	if used := processorTime(t) - start; used > 5*time.Second {
		t.Errorf("refusing full bodies used the processor for %s", used)
	}
	stored := order{Title: "x", Address: address{Street: "y"}, Tags: slices.Repeat([]string{"a"}, 2*maximumRows)}
	if received, state := submit(t, url.Values{"title": {"z"}}, stored); !state.IsValid() || len(received.Tags) != len(stored.Tags) {
		t.Errorf("a long stored list was changed: %d tags, %v", len(received.Tags), state.Errors())
	}
}

func TestNestedJSONIsLimited(t *testing.T) {
	nest := func(depth int) string { return strings.Repeat("[", depth) + strings.Repeat("]", depth) }
	for depth, isRefused := range map[int]bool{maximumDepth: false, maximumDepth + 1: true, 9_000: true} {
		body := `{"title":"x","address":{"street":"y"},"payload":` + nest(depth) + `}`
		_, fromJSON, err := Parse(jsonMediaType, []byte(body), order{})
		if err != nil {
			t.Fatal(err)
		}
		_, fromForm := submit(t, url.Values{"title": {"x"}, "address.street": {"y"}, "payload": {nest(depth)}}, order{})
		for source, state := range map[string]State{"JSON": fromJSON, "form": fromForm} {
			refusal := state.Error("payload")
			if (refusal == "Payload has more than 20 levels of nesting.") != isRefused || isRefused == state.IsValid() {
				t.Errorf("%s with %d levels: %v", source, depth, state.Errors())
			}
			if size := len(state.Value("payload")); size > 100*depth {
				t.Errorf("%s with %d levels became %d characters", source, depth, size)
			}
		}
	}
	if isTooDeep([]byte(`"\\\"`+strings.Repeat("[", 50)+`"`)) || !isTooDeep([]byte(`["\\",`+nest(maximumDepth)+`]`)) {
		t.Error("brackets inside text were counted as nesting")
	}
}

func TestErrorLookupsStayFast(t *testing.T) {
	problems := data.FieldErrors{}
	for index := range maximumRows {
		for _, name := range []string{"productId", "quantity", "gift", "options"} {
			problems[itemName("lines", index)+"."+name] = "Is required."
		}
	}
	state := State{}.WithErrors(problems)
	start := processorTime(t)
	for index := range maximumRows {
		for range 12 {
			if state.Error(itemName("lines", index)+".valid") != "" || state.Error(itemName("lines", index)+".gift") == "" {
				t.Fatal("errors are mixed up")
			}
		}
	}
	if used := processorTime(t) - start; used > time.Second {
		t.Errorf("used the processor for %s", used)
	}
}

func TestErrorsOfListItemsShowAtTheirList(t *testing.T) {
	state := State{}.WithErrors(data.FieldErrors{"tags[1]": "Second.", "tags[0]": "First.", "lines[0].quantity": "Quantity."})
	if state.Error("tags") != "First. Second." || state.Error("lines") != "" || state.Error("lines[0].quantity") != "Quantity." {
		t.Errorf("got %q and %q", state.Error("tags"), state.Error("lines"))
	}
	for _, problem := range state.Problems() {
		if problem.Field != "tags" && problem.Field != "lines[0].quantity" {
			t.Errorf("%q has no input to link to", problem.Field)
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
