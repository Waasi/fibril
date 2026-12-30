package storetest

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/datatest"
	"github.com/waasi/fibril/pkgs/models"
)

func Run(t *testing.T, open Open) {
	t.Run("documents round trip", func(t *testing.T) { checkRoundTrip(t, open(t)) })
	t.Run("queries", func(t *testing.T) { checkQueries(t, open(t)) })
	t.Run("invalid fields in queries", func(t *testing.T) { checkInvalidFields(t, open(t)) })
	t.Run("paging shows every document once", func(t *testing.T) { checkPaging(t, open(t)) })
	t.Run("find one", func(t *testing.T) { checkFindOne(t, open(t)) })
	t.Run("update replaces fields and keeps the record", func(t *testing.T) { checkUpdate(t, open(t)) })
	t.Run("invalid documents are not saved", func(t *testing.T) { checkValidation(t, open(t)) })
	t.Run("missing documents", func(t *testing.T) { checkMissing(t, open(t)) })
	t.Run("chosen ids", func(t *testing.T) { checkChosenIDs(t, open(t)) })
	t.Run("saved documents are copies", func(t *testing.T) { checkCopies(t, open(t)) })
	t.Run("canceled requests", func(t *testing.T) { checkCancellation(t, open(t)) })
}

func checkRoundTrip(t *testing.T, store data.Store[Invoice]) {
	discount, notes, due := datatest.Decimal("0.10"), "", time.Date(2024, 2, 29, 1, 2, 3, 4_000_000, time.UTC)
	created := datatest.Seed(t, store, Invoice{
		Title: "$march", Rate: 0.1, Paid: true, CompanyID: company, Notes: &notes, DueAt: &due, Discount: &discount,
		Amount: datatest.Decimal("1234567890123456789012345678.90"),
		Tags:   []string{"a", "b"},
		Lines:  []Line{{ProductID: company, Price: datatest.Decimal("9.90")}},
		Extra:  map[string]any{"nested": map[string]any{"product": company, "price": discount}},
		Receipt: &data.File{
			Key: "files/receipt", Name: "receipt.pdf", Size: 3 << 30, Type: "application/pdf", UploadedAt: due, URL: "https://storage.example/expires",
		},
	})[0]
	created.Receipt.URL = ""
	if created.ID.IsZero() || created.CreatedAt.IsZero() || !created.CreatedAt.Equal(created.UpdatedAt) {
		t.Errorf("missing id or timestamps: %+v", created.Record)
	}
	found, err := store.FindByID(t.Context(), created.ID)
	if err != nil || !reflect.DeepEqual(found, created) {
		t.Errorf("got  %+v, %v\nwant %+v", found, err, created)
	}
	if found.Amount.String() != "1234567890123456789012345678.90" || found.Discount.String() != "0.10" {
		t.Errorf("decimals changed: %s, %s", found.Amount, found.Discount)
	}
	empty := datatest.Seed(t, store, Invoice{Title: "empty"})[0]
	if found, err = store.FindByID(t.Context(), empty.ID); err != nil {
		t.Fatal(err)
	}
	datatest.Same(t, found, empty)
}

func checkQueries(t *testing.T, store data.Store[Invoice]) {
	early, late := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	note := "call"
	created := datatest.Seed(t, store,
		Invoice{Title: "a", Total: 1, Rate: 0.5, Amount: datatest.Decimal("1.5"), Tags: []string{"m", "z"}, Lines: []Line{{ProductID: company, Quantity: 1}, {Quantity: 9}}},
		Invoice{Title: "b", Total: 2, Rate: 2, Amount: datatest.Decimal("2.5"), CompanyID: company, Notes: &note, DueAt: &late, Paid: true},
		Invoice{Title: "c", Total: 3, Rate: 2.5, Amount: datatest.Decimal("10"), Tags: []string{"b"}, DueAt: &early, Extra: map[string]any{"size": 4, "price": 0.1}},
		Invoice{Title: "d", Total: 3, Rate: -1, Amount: datatest.Decimal("20"), Lines: []Line{{Quantity: 5}}, Extra: map[string]any{"size": "large", "price": datatest.Decimal("0.1")}},
	)
	for name, test := range map[string]struct {
		query data.Query
		want  string
	}{
		"everything":                 {data.Query{}, "a b c d"},
		"equals":                     {data.Where(data.Equal("title", "b")), "b"},
		"equals id":                  {data.Where(data.Equal("id", created[2].ID)), "c"},
		"equals reference":           {data.Where(data.Equal("companyId", company)), "b"},
		"equals no reference":        {data.Where(data.Equal("companyId", data.ID(""))), "a c d"},
		"equals bool":                {data.Where(data.Equal("paid", true)), "b"},
		"equals time":                {data.Where(data.Equal("dueAt", early)), "c"},
		"equals another number type": {data.Where(data.Equal("rate", 2)), "b"},
		"equals another type":        {data.Where(data.Equal("total", "3")), ""},
		"equals nested":              {data.Where(data.Equal("lines.productId", company)), "a"},
		"equals by position":         {data.Where(data.Equal("lines.0.quantity", 9)), ""},
		"equals nothing by position": {data.Where(data.Equal("tags.0", nil)), "b d"},
		"sort by position":           {data.Query{}.SortByDescending("tags.1"), "a d c b"},
		"equals list element":        {data.Where(data.Equal("tags", "z")), "a"},
		"equals whole list":          {data.Where(data.Equal("tags", []string{"m", "z"})), "a"},
		"equals reordered list":      {data.Where(data.Equal("tags", []string{"z", "m"})), ""},
		"equals missing":             {data.Where(data.Equal("notes", nil)), "a c d"},
		"equals unknown field":       {data.Where(data.Equal("nothing", 1)), ""},
		"values are data":            {data.Where(data.Equal("title", map[string]any{"$ne": "a"})), ""},
		"not equals":                 {data.Where(data.NotEqual("title", "b")), "a c d"},
		"not equals missing":         {data.Where(data.NotEqual("notes", nil)), "b"},
		"not equals list element":    {data.Where(data.NotEqual("tags", "z")), "b c d"},
		"greater than":               {data.Where(data.GreaterThan("total", 2)), "c d"},
		"greater than itself":        {data.Where(data.GreaterThan("total", 3)), ""},
		"greater than skips missing": {data.Where(data.GreaterThan("dueAt", early)), "b"},
		"greater than in a list":     {data.Where(data.GreaterThan("lines.quantity", 5)), "a"},
		"greater than skips types":   {data.Where(data.GreaterThan("extra.size", 1)), "c"},
		"less than":                  {data.Where(data.LessThan("total", 2)), "a"},
		"less than negative":         {data.Where(data.LessThan("rate", 0)), "d"},
		"less than time":             {data.Where(data.LessThan("dueAt", late)), "c"},
		"decimals compare":           {data.Where(data.GreaterThan("amount", datatest.Decimal("2.50"))), "c d"},
		"decimals equal":             {data.Where(data.Equal("amount", datatest.Decimal("2.500"))), "b"},
		"floats are exact":           {data.Where(data.Equal("extra.price", 0.1)), "c"},
		"floats aren't decimals":     {data.Where(data.Equal("extra.price", datatest.Decimal("0.1"))), "d"},
		"floats pass their decimal":  {data.Where(data.GreaterThan("extra.price", datatest.Decimal("0.1"))), "c"},
		"nothing passes no number":   {data.Where(data.GreaterThan("extra.price", math.NaN())), ""},
		"text ignores no case":       {data.Where(data.Equal("title", "B")), ""},
		"in":                         {data.Where(data.In("title", "a", "d", "z")), "a d"},
		"in ids":                     {data.Where(data.In("id", created[0].ID, created[3].ID)), "a d"},
		"in list elements":           {data.Where(data.In("tags", "b", "m")), "a c"},
		"in nothing":                 {data.Where(data.In[string]("title")), ""},
		"several":                    {data.Where(data.Equal("total", 3), data.NotEqual("title", "c")), "d"},
		"same field twice":           {data.Where(data.GreaterThan("total", 1), data.LessThan("total", 3)), "b"},
		"or":                         {data.Where(data.Or(data.Equal("title", "a"), data.Equal("total", 3))), "a c d"},
		"and inside or":              {data.Where(data.Or(data.And(data.Equal("total", 3), data.Equal("title", "d")), data.Equal("title", "a"))), "a d"},
		"empty and":                  {data.Where(data.And()), "a b c d"},
		"empty or":                   {data.Where(data.Or()), ""},
		"sort":                       {data.Query{}.SortByDescending("title"), "d c b a"},
		"sort by two":                {data.Query{}.SortByDescending("total").SortBy("title"), "c d b a"},
		"sort twice by one field":    {data.Query{}.SortBy("title").SortByDescending("title"), "a b c d"},
		"sort by float":              {data.Query{}.SortBy("rate"), "d a b c"},
		"sort by decimal":            {data.Query{}.SortByDescending("amount"), "d c b a"},
		"sort by bool":               {data.Query{}.SortByDescending("paid"), "b d c a"},
		"sort missing first":         {data.Query{}.SortBy("dueAt"), "a d c b"},
		"sort missing last":          {data.Query{}.SortByDescending("dueAt"), "b c d a"},
		"sort by smallest element":   {data.Query{}.SortBy("tags"), "b d c a"},
		"sort by largest element":    {data.Query{}.SortByDescending("tags"), "a c d b"},
		"sort by nested":             {data.Query{}.SortByDescending("lines.quantity"), "a d c b"},
		"sort by mixed types":        {data.Query{}.SortBy("extra.size"), "a b c d"},
		"newest of equals":           {data.Query{}.SortByDescending("total"), "d c b a"},
		"oldest of equals":           {data.Query{}.SortBy("total"), "a b c d"},
		"sort by id":                 {data.Query{}.SortByDescending("id"), "d c b a"},
		"second page":                {data.Query{}.Page(2).PageSize(3), "d"},
		"past the last":              {data.Query{}.Page(9), ""},
		"past any possible":          {data.Query{}.Page(math.MaxInt), ""},
	} {
		page, err := store.Find(t.Context(), test.query)
		if err != nil || titles(page) != test.want {
			t.Errorf("%s: Find got %q, %v, want %q", name, titles(page), err, test.want)
		}
		if count, err := store.Count(t.Context(), test.query); err != nil || count != page.Total {
			t.Errorf("%s: Count got %d, %v, want %d", name, count, err, page.Total)
		}
	}
}

func checkInvalidFields(t *testing.T, store data.Store[Invoice]) {
	for _, field := range []string{"", "$where", "a\x00b"} {
		if _, err := store.Find(t.Context(), data.Where(data.Equal(field, 1))); !errors.Is(err, data.ErrInvalidField) {
			t.Errorf("filter on %q: %v", field, err)
		}
		if _, err := store.Count(t.Context(), data.Where(data.Or(data.Equal(field, 1)))); !errors.Is(err, data.ErrInvalidField) {
			t.Errorf("count %q: %v", field, err)
		}
		if _, err := store.FindOne(t.Context(), data.Query{}.SortBy(field)); !errors.Is(err, data.ErrInvalidField) {
			t.Errorf("sort by %q: %v", field, err)
		}
	}
}

func checkPaging(t *testing.T, store data.Store[Invoice]) {
	datatest.Seed(t, store, slices.Repeat([]Invoice{{Title: "same"}}, 30)...)
	seen := map[data.ID]bool{}
	for number := 1; ; number++ {
		page, err := store.Find(t.Context(), data.Query{}.SortBy("title").Page(number).PageSize(7))
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 30 || page.Page != number || page.PageSize != 7 || page.HasMore != (number < 5) {
			t.Fatalf("page %d: total %d, page %d of size %d, more %t", number, page.Total, page.Page, page.PageSize, page.HasMore)
		}
		for _, item := range page.Items {
			seen[item.ID] = true
		}
		if !page.HasMore {
			break
		}
	}
	if len(seen) != 30 {
		t.Errorf("paging showed %d of 30 documents", len(seen))
	}
	if page, err := store.Find(t.Context(), data.Where(data.Equal("title", "none"))); err != nil || page.Items == nil || page.Total != 0 {
		t.Errorf("an empty page: %+v, %v", page, err)
	}
}

func checkFindOne(t *testing.T, store data.Store[Invoice]) {
	datatest.Seed(t, store, Invoice{Title: "one", Total: 1}, Invoice{Title: "two", Total: 2})
	if found, err := store.FindOne(t.Context(), data.Query{}.SortByDescending("total")); err != nil || found.Title != "two" {
		t.Errorf("got %+v, %v", found, err)
	}
	if _, err := store.FindOne(t.Context(), data.Where(data.Equal("title", "three"))); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("no match: %v", err)
	}
}

func checkUpdate(t *testing.T, store data.Store[Invoice]) {
	created := datatest.Seed(t, store, Invoice{Title: "one", Total: 5, Extra: map[string]any{"old": "value"}})[0]
	replacement := Invoice{Title: "$title", Record: data.Record{ID: unknown, CreatedAt: time.Unix(0, 0)}}
	updated, err := store.UpdateByID(t.Context(), created.ID, replacement)
	for err == nil && !updated.UpdatedAt.After(created.UpdatedAt) && time.Since(created.UpdatedAt) < time.Minute {
		updated, err = store.UpdateByID(t.Context(), created.ID, replacement)
	}
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != created.ID || !updated.CreatedAt.Equal(created.CreatedAt) || !updated.UpdatedAt.After(created.UpdatedAt) {
		t.Errorf("record: got %+v, created %+v", updated.Record, created.Record)
	}
	if updated.Title != "$title" || updated.Total != 0 || updated.Extra != nil {
		t.Errorf("fields were not replaced: %+v", updated)
	}
	if found, err := store.FindByID(t.Context(), created.ID); err != nil || !reflect.DeepEqual(found, updated) {
		t.Errorf("stored %+v, %v, returned %+v", found, err, updated)
	}
	if _, err := store.FindByID(t.Context(), unknown); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("the update moved the document: %v", err)
	}
}

func checkValidation(t *testing.T, store data.Store[Invoice]) {
	created := datatest.Seed(t, store, Invoice{Title: "one"})[0]
	for name, test := range map[string]struct {
		document Invoice
		field    string
		cause    error
	}{
		"required":          {Invoice{}, "title", nil},
		"invalid reference": {Invoice{Title: "two", CompanyID: "nope"}, "companyId", data.ErrInvalidID},
		"nested reference":  {Invoice{Title: "two", Lines: []Line{{ProductID: "nope"}}}, "lines[0].productId", data.ErrInvalidID},
		"too many digits":   {Invoice{Title: "two", Amount: datatest.Decimal(strings.Repeat("1234567", 6))}, "amount", data.ErrInvalidDecimal},
	} {
		_, createErr := store.Create(t.Context(), test.document)
		_, updateErr := store.UpdateByID(t.Context(), created.ID, test.document)
		for _, err := range []error{createErr, updateErr} {
			if fields, ok := data.FieldErrorsOf(err); !ok || fields[test.field] == "" || test.cause != nil && !errors.Is(err, test.cause) {
				t.Errorf("%s: got %v with fields %v", name, err, fields)
			}
			if !errors.Is(err, models.ErrRefused) {
				t.Errorf("%s: nothing says that %v means it wasn't saved", name, err)
			}
		}
	}
	page, err := store.Find(t.Context(), data.Query{})
	if err != nil {
		t.Fatal(err)
	}
	datatest.Same(t, page.Items, []Invoice{created})
}

func checkMissing(t *testing.T, store data.Store[Invoice]) {
	created := datatest.Seed(t, store, Invoice{Title: "one"}, Invoice{Title: "two"})
	if err := store.DeleteByID(t.Context(), created[0].ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []data.ID{created[0].ID, unknown, "", "nope"} {
		_, findErr := store.FindByID(t.Context(), id)
		_, updateErr := store.UpdateByID(t.Context(), id, Invoice{Title: "x"})
		for _, err := range []error{findErr, updateErr, store.DeleteByID(t.Context(), id)} {
			if !errors.Is(err, data.ErrNotFound) {
				t.Errorf("%q: got %v", id, err)
			}
		}
	}
	if count, err := store.Count(t.Context(), data.Query{}); err != nil || count != 1 {
		t.Errorf("%d documents left, %v", count, err)
	}
}

func checkChosenIDs(t *testing.T, store data.Store[Invoice]) {
	created := datatest.Seed(t, store, Invoice{Title: "one", Record: data.Record{ID: company}})[0]
	if created.ID != company {
		t.Errorf("the id became %q", created.ID)
	}
	uppercase := data.ID(strings.ToUpper(company.String()))
	if found, err := store.FindByID(t.Context(), uppercase); err != nil || found.ID != company {
		t.Errorf("uppercase id: %+v, %v", found.Record, err)
	}
	if _, err := store.Create(t.Context(), Invoice{Title: "two", Record: data.Record{ID: uppercase}}); !errors.Is(err, data.ErrDuplicate) {
		t.Errorf("a second document with the same id: got %v", err)
	}
	if err := store.DeleteByID(t.Context(), uppercase); err != nil {
		t.Errorf("delete by uppercase id: %v", err)
	}
}

func checkCopies(t *testing.T, store data.Store[Invoice]) {
	created := datatest.Seed(t, store, Invoice{Title: "one", Tags: []string{"kept"}})[0]
	created.Tags[0] = "changed"
	found, err := store.FindByID(t.Context(), created.ID)
	if err != nil || found.Tags[0] != "kept" {
		t.Fatalf("got %v, %v", found.Tags, err)
	}
	found.Tags[0] = "changed"
	if again, err := store.FindByID(t.Context(), created.ID); err != nil || again.Tags[0] != "kept" {
		t.Errorf("got %v, %v", again.Tags, err)
	}
}

func checkCancellation(t *testing.T, store data.Store[Invoice]) {
	created := datatest.Seed(t, store, Invoice{Title: "one"})[0]
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, createErr := store.Create(ctx, Invoice{Title: "two"})
	_, findErr := store.Find(ctx, data.Query{})
	_, updateErr := store.UpdateByID(ctx, created.ID, Invoice{Title: "two"})
	for _, err := range []error{createErr, findErr, updateErr, store.DeleteByID(ctx, created.ID)} {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	}
	if found, err := store.FindByID(t.Context(), created.ID); err != nil || found.Title != "one" {
		t.Errorf("a canceled request changed the document: %+v, %v", found, err)
	}
}

func titles(page data.Page[Invoice]) string {
	var found []string
	for _, item := range page.Items {
		found = append(found, item.Title)
	}
	return strings.Join(found, " ")
}
