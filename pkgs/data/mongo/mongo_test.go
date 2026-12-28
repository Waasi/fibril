package mongo_test

import (
	"cmp"
	"errors"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	driver "go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/mongo"
	"github.com/waasi/fibril/pkgs/data/mongo/mongotest"
)

type line struct {
	ProductID data.ID      `json:"productId" bson:"productId"`
	Price     data.Decimal `json:"price" bson:"price"`
}

type invoice struct {
	data.Record `bson:",inline"`
	Title       string         `json:"title" bson:"title" validate:"required"`
	Total       int            `json:"total" bson:"total"`
	Amount      data.Decimal   `json:"amount" bson:"amount"`
	CompanyID   data.ID        `json:"companyId" bson:"companyId"`
	Discount    *data.Decimal  `json:"discount" bson:"discount,omitempty"`
	Lines       []line         `json:"lines" bson:"lines,omitempty" validate:"dive"`
	Extra       map[string]any `json:"extra" bson:"extra,omitempty"`
}

var _ data.Store[invoice] = mongo.Store[invoice, *invoice]{}

func open(t *testing.T) mongo.Store[invoice, *invoice] {
	t.Helper()
	return mongo.NewStore[invoice](mongotest.Database(t), "invoices")
}

func decimalOf(t *testing.T, text string) data.Decimal {
	t.Helper()
	parsed, err := data.ParseDecimal(text)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func seed(t *testing.T, store mongo.Store[invoice, *invoice], invoices ...invoice) []invoice {
	t.Helper()
	var created []invoice
	for _, document := range invoices {
		saved, err := store.Create(t.Context(), document)
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, saved)
	}
	return created
}

func titles(page data.Page[invoice]) string {
	var found []string
	for _, item := range page.Items {
		found = append(found, item.Title)
	}
	return strings.Join(found, " ")
}

func TestDocumentsRoundTrip(t *testing.T) {
	store := open(t)
	discount := decimalOf(t, "0.10")
	product := data.ID(bson.NewObjectID().Hex())
	created := seed(t, store, invoice{
		Title:     "$march",
		Amount:    decimalOf(t, "1234567890123456789012345678.90"),
		CompanyID: product,
		Discount:  &discount,
		Lines:     []line{{ProductID: product, Price: decimalOf(t, "9.90")}},
		Extra:     map[string]any{"nested": map[string]any{"product": product, "price": discount}},
	})[0]
	if created.ID.IsZero() || created.CreatedAt.IsZero() || created.CreatedAt != created.UpdatedAt {
		t.Errorf("missing id or timestamps: %+v", created.Record)
	}
	found, err := store.FindByID(t.Context(), created.ID)
	if err != nil || !reflect.DeepEqual(found, created) {
		t.Errorf("got  %+v, %v\nwant %+v", found, err, created)
	}
	if found.Amount.String() != "1234567890123456789012345678.90" || found.Discount.String() != "0.10" {
		t.Errorf("decimals changed: %s, %s", found.Amount, found.Discount)
	}
	var stored bson.Raw
	if stored, err = store.Collection().FindOne(t.Context(), bson.D{}).Raw(); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bson.Type{
		"_id": bson.TypeObjectID, "companyId": bson.TypeObjectID, "lines.0.productId": bson.TypeObjectID, "extra.nested.product": bson.TypeObjectID,
		"amount": bson.TypeDecimal128, "discount": bson.TypeDecimal128, "lines.0.price": bson.TypeDecimal128,
		"createdAt": bson.TypeDateTime, "updatedAt": bson.TypeDateTime,
	} {
		if value, err := stored.LookupErr(strings.Split(path, ".")...); err != nil || value.Type != want {
			t.Errorf("%s is stored as %s, want %s (%v)", path, value.Type, want, err)
		}
	}
}

func TestEmptyReferencesAreStoredAsNull(t *testing.T) {
	store := open(t)
	created := seed(t, store, invoice{Title: "one"})[0]
	found, err := store.FindOne(t.Context(), data.Where(data.Equal("companyId", data.ID(""))))
	if err != nil || found.ID != created.ID || !found.CompanyID.IsZero() {
		t.Errorf("got %+v, %v", found, err)
	}
}

func TestQueryOperators(t *testing.T) {
	store := open(t)
	company := data.ID(bson.NewObjectID().Hex())
	created := seed(t, store,
		invoice{Title: "a", Total: 1, Amount: decimalOf(t, "1.5"), Lines: []line{{ProductID: company}}},
		invoice{Title: "b", Total: 2, Amount: decimalOf(t, "2.5"), CompanyID: company},
		invoice{Title: "c", Total: 3, Amount: decimalOf(t, "10")},
		invoice{Title: "d", Total: 3, Amount: decimalOf(t, "20")},
	)
	for name, test := range map[string]struct {
		query data.Query
		want  string
	}{
		"everything":        {data.Query{}, "a b c d"},
		"equals":            {data.Where(data.Equal("title", "b")), "b"},
		"equals id":         {data.Where(data.Equal("id", created[2].ID)), "c"},
		"equals reference":  {data.Where(data.Equal("companyId", company)), "b"},
		"equals nested":     {data.Where(data.Equal("lines.productId", company)), "a"},
		"values are data":   {data.Where(data.Equal("title", bson.D{{Key: "$ne", Value: "a"}})), ""},
		"not equals":        {data.Where(data.NotEqual("title", "b")), "a c d"},
		"greater than":      {data.Where(data.GreaterThan("total", 2)), "c d"},
		"less than":         {data.Where(data.LessThan("total", 2)), "a"},
		"decimals compare":  {data.Where(data.GreaterThan("amount", decimalOf(t, "2.50"))), "c d"},
		"in":                {data.Where(data.In("title", "a", "d", "z")), "a d"},
		"in ids":            {data.Where(data.In("id", created[0].ID, created[3].ID)), "a d"},
		"in nothing":        {data.Where(data.In[string]("title")), ""},
		"several":           {data.Where(data.Equal("total", 3), data.NotEqual("title", "c")), "d"},
		"same field twice":  {data.Where(data.GreaterThan("total", 1), data.LessThan("total", 3)), "b"},
		"or":                {data.Where(data.Or(data.Equal("title", "a"), data.Equal("total", 3))), "a c d"},
		"and inside or":     {data.Where(data.Or(data.And(data.Equal("total", 3), data.Equal("title", "d")), data.Equal("title", "a"))), "a d"},
		"empty and":         {data.Where(data.And()), "a b c d"},
		"empty or":          {data.Where(data.Or()), ""},
		"sort":              {data.Query{}.SortByDescending("title"), "d c b a"},
		"sort by two":       {data.Query{}.SortByDescending("total").SortBy("title"), "c d b a"},
		"newest of equals":  {data.Query{}.SortByDescending("total"), "d c b a"},
		"oldest of equals":  {data.Query{}.SortBy("total"), "a b c d"},
		"sort by id":        {data.Query{}.SortByDescending("id"), "d c b a"},
		"second page":       {data.Query{}.Page(2).PageSize(3), "d"},
		"past the last":     {data.Query{}.Page(9), ""},
		"past any possible": {data.Query{}.Page(math.MaxInt), ""},
	} {
		t.Run(name, func(t *testing.T) {
			page, err := store.Find(t.Context(), test.query)
			if err != nil || titles(page) != test.want {
				t.Errorf("Find: got %q, %v, want %q", titles(page), err, test.want)
			}
			count, err := store.Count(t.Context(), test.query)
			if err != nil || count != page.Total {
				t.Errorf("Count: got %d, %v, want %d", count, err, page.Total)
			}
		})
	}
	for _, field := range []string{"", "$where", "a\x00b"} {
		if _, err := store.Find(t.Context(), data.Where(data.Equal(field, 1))); !errors.Is(err, data.ErrInvalidField) {
			t.Errorf("filter on %q: %v", field, err)
		}
		if _, err := store.FindOne(t.Context(), data.Query{}.SortBy(field)); !errors.Is(err, data.ErrInvalidField) {
			t.Errorf("sort by %q: %v", field, err)
		}
	}
}

func TestEqualSortValuesNeverRepeatAcrossPages(t *testing.T) {
	store := open(t)
	seed(t, store, slices.Repeat([]invoice{{Title: "same"}}, 30)...)
	seen := map[data.ID]bool{}
	for number := 1; ; number++ {
		page, err := store.Find(t.Context(), data.Query{}.SortBy("title").Page(number).PageSize(7))
		if err != nil {
			t.Fatal(err)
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
}

func TestUpdateReplacesFieldsAndKeepsTheRecord(t *testing.T) {
	store := open(t)
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	created, err := store.Modify(t.Context(),
		seed(t, store, invoice{Title: "one", Total: 5, Extra: map[string]any{"old": "value"}})[0].ID,
		bson.M{"$set": bson.M{"createdAt": past, "updatedAt": past}})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := store.UpdateByID(t.Context(), created.ID, invoice{Title: "$title"})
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
}

func TestInvalidDocumentsAreNotSaved(t *testing.T) {
	store := open(t)
	created := seed(t, store, invoice{Title: "one"})[0]
	_, createErr := store.Create(t.Context(), invoice{})
	_, updateErr := store.UpdateByID(t.Context(), created.ID, invoice{})
	for _, err := range []error{createErr, updateErr} {
		if fields, ok := data.FieldErrorsOf(err); !ok || fields["title"] != "Title is required." {
			t.Errorf("got %v", err)
		}
	}
	if _, err := store.Create(t.Context(), invoice{Title: "two", CompanyID: "nope"}); !errors.Is(err, data.ErrInvalidID) {
		t.Errorf("invalid reference: %v", err)
	}
	if _, err := store.Create(t.Context(), invoice{Title: "two", Amount: decimalOf(t, strings.Repeat("1234567", 6))}); !errors.Is(err, data.ErrInvalidDecimal) {
		t.Errorf("too many digits: %v", err)
	}
	if count, err := store.Count(t.Context(), data.Query{}); err != nil || count != 1 {
		t.Errorf("%d documents, %v", count, err)
	}
}

func TestMissingDocuments(t *testing.T) {
	store := open(t)
	created := seed(t, store, invoice{Title: "one"})[0]
	if err := store.DeleteByID(t.Context(), created.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []data.ID{created.ID, "", "nope"} {
		_, findErr := store.FindByID(t.Context(), id)
		_, updateErr := store.UpdateByID(t.Context(), id, invoice{Title: "x"})
		_, modifyErr := store.Modify(t.Context(), id, bson.M{})
		for _, err := range []error{findErr, updateErr, modifyErr, store.DeleteByID(t.Context(), id)} {
			if !errors.Is(err, data.ErrNotFound) {
				t.Errorf("%q: got %v", id, err)
			}
		}
	}
	if _, err := store.FindOne(t.Context(), data.Where(data.Equal("title", "one"))); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("FindOne: %v", err)
	}
}

func TestMongoOnlyOperations(t *testing.T) {
	store := open(t)
	company := data.ID(bson.NewObjectID().Hex())
	created := seed(t, store, invoice{Title: "one", Total: 1}, invoice{Title: "two", Total: 2})
	set := bson.M{"companyId": company}
	modified, err := store.Modify(t.Context(), created[0].ID, bson.M{"$inc": bson.M{"total": 4}, "$set": set})
	if err != nil || modified.Total != 5 || modified.CompanyID != company || modified.Title != "one" || modified.UpdatedAt.Before(created[0].UpdatedAt) {
		t.Errorf("Modify: got %+v, %v", modified, err)
	}
	if len(set) != 1 {
		t.Errorf("Modify changed its argument: %v", set)
	}
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if kept, err := store.Modify(t.Context(), created[1].ID, bson.M{"$set": bson.D{{Key: "updatedAt", Value: past}}}); err != nil || !kept.UpdatedAt.Equal(past) {
		t.Errorf("an explicit updatedAt became %v, %v", kept.UpdatedAt, err)
	}
	totals, err := store.Aggregate(t.Context(), driver.Pipeline{{{Key: "$group", Value: bson.M{"_id": nil, "total": bson.M{"$sum": "$total"}}}}})
	if err != nil || len(totals) != 1 || totals[0]["total"] != int32(7) {
		t.Errorf("Aggregate: %v, %v", totals, err)
	}
	if err := errors.Join(store.EnsureIndexes(t.Context()), store.EnsureIndexes(t.Context(), "companyId", "lines.productId"), store.EnsureIndexes(t.Context(), "companyId")); err != nil {
		t.Fatal(err)
	}
	indexes, err := store.Collection().Indexes().ListSpecifications(t.Context())
	if err != nil || len(indexes) != 3 {
		t.Errorf("indexes: %+v, %v", indexes, err)
	}
}

func TestConnectExplainsWhyItFailed(t *testing.T) {
	database := mongotest.Database(t)
	address, err := url.Parse(cmp.Or(os.Getenv(mongotest.AddressVariable), os.Getenv(mongo.AddressVariable)))
	if err != nil {
		t.Fatal(err)
	}
	address.User = url.UserPassword("nobody", "secret")
	t.Setenv(mongo.AddressVariable, address.String())
	t.Setenv(mongo.DatabaseVariable, database.Name())
	_, err = mongo.Connect(t.Context())
	if !errors.Is(err, mongo.ErrUnreachable) || !strings.Contains(err.Error(), "auth") || strings.Contains(err.Error(), "secret") {
		t.Errorf("got %v", err)
	}
}

func TestOpenReadsTheEnvironment(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{"go.mod": "module demo\n", ".env": "MONGO_URI=mongodb://ada:secret@127.0.0.1:1\nMONGO_DB=demo\n"} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	folder := filepath.Join(root, "pkgs", "mongo")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{mongo.AddressVariable, mongo.DatabaseVariable} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(t.TempDir())
	if _, err := mongo.Open(); !errors.Is(err, mongo.ErrNotConfigured) {
		t.Errorf("without settings: %v", err)
	}
	t.Chdir(folder)
	t.Setenv(mongo.DatabaseVariable, "chosen")
	database, err := mongo.Open()
	if err != nil || database.Name() != "chosen" {
		t.Fatalf("got %v, %v", database, err)
	}
	if _, err := mongo.Connect(t.Context()); !errors.Is(err, mongo.ErrUnreachable) || !strings.Contains(err.Error(), "127.0.0.1:1") || strings.Contains(err.Error(), "secret") {
		t.Errorf("unreachable: %v", err)
	}
}
