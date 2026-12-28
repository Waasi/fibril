package mongo_test

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	driver "go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/datatest"
	"github.com/waasi/fibril/pkgs/data/mongo"
	"github.com/waasi/fibril/pkgs/data/mongo/mongotest"
	"github.com/waasi/fibril/pkgs/data/storetest"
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

func TestTheMongoStoreBehavesLikeAnyStore(t *testing.T) {
	storetest.Run(t, func(t *testing.T) data.Store[storetest.Invoice] {
		return mongo.NewStore[storetest.Invoice](mongotest.Database(t), "invoices")
	})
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

func TestTheInMemoryStoreAnswersLikeMongoDB(t *testing.T) {
	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	values := []any{
		nil, 0, 1, -1, int64(9007199254740993), float64(9007199254740992), int64(math.MaxInt64), float64(math.MaxInt64), 1.0, 0.1, 9.99, 0.5, math.Copysign(0, -1), math.NaN(), math.Inf(1), math.Inf(-1), 1e300, 5e-324,
		datatest.Decimal("0.1"), datatest.Decimal("9.99"), datatest.Decimal("0.50"), datatest.Decimal("9007199254740993"), datatest.Decimal("0.1000000000000000055511151231257827"), datatest.Decimal("0.1000000000000000055511151231257828"),
		"", "a", "B", "1", true, false, day, day.Add(time.Hour), bson.NewObjectIDFromTimestamp(day),
		[]any{}, []any{1, 2}, []any{0.1, "a"}, []any{[]any{1}}, []any{nil}, map[string]any{}, map[string]any{"a": 1}, map[string]any{"a": 1.0}, map[string]any{"b": 1},
	}
	wanted := slices.Clone(values)
	for _, text := range []string{"NaN", "Infinity", "-Infinity"} {
		number, err := bson.ParseDecimal128(text)
		if err != nil {
			t.Fatal(err)
		}
		wanted = append(wanted, number)
	}
	stored := mongo.NewStore[storetest.Invoice](mongotest.Database(t), "invoices")
	inMemory := datatest.NewStore[storetest.Invoice]()
	for index, value := range values {
		next := values[(index+1)%len(values)]
		first, second := map[string]any{"value": value}, map[string]any{"value": next}
		rows := []any{[]any{first, second, 1}, []any{first, second}, []any{}, []any{first}, []any{[]any{first}, second}, first, []any{value, next}, []any{map[string]any{"value": []any{value, next}}}}[index%8]
		invoice := storetest.Invoice{Title: strconv.Itoa(index), Extra: map[string]any{"value": value, "rows": rows}}
		invoice.ID = data.ID(bson.NewObjectID().Hex())
		datatest.Seed(t, stored, invoice)
		datatest.Seed(t, inMemory, invoice)
	}
	compare := func(name string, query data.Query) {
		want, got := titlesOf(t, stored, query), titlesOf(t, inMemory, query)
		if !slices.Equal(got, want) {
			t.Errorf("%s: in memory %v, in MongoDB %v", name, got, want)
		}
	}
	for _, field := range []string{"extra.value", "extra.rows.value", "extra.rows.1.value", "extra.rows.0.value", "extra.rows.1", "extra.rows"} {
		compare("sort by "+field, data.Query{}.SortBy(field))
		compare("sort descending by "+field, data.Query{}.SortByDescending(field))
		for _, value := range wanted {
			for name, condition := range map[string]data.Condition{
				"equal to": data.Equal(field, value), "not equal to": data.NotEqual(field, value), "greater than": data.GreaterThan(field, value), "less than": data.LessThan(field, value), "in": data.In(field, value, "a"),
			} {
				compare(fmt.Sprintf("%s %s %T(%v)", field, name, value, value), data.Where(condition))
			}
		}
	}
}

func titlesOf(t *testing.T, store data.Store[storetest.Invoice], query data.Query) []string {
	t.Helper()
	page, err := store.Find(t.Context(), query.PageSize(100))
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, invoice := range page.Items {
		titles = append(titles, invoice.Title)
	}
	return titles
}

func TestErrorsNameTheAddressWithoutCredentials(t *testing.T) {
	for address, want := range map[string]string{
		"mongodb+srv://ada:secret@cluster0.invalid/shop":  "at cluster0.invalid: ",
		"mongodb://ada:sec/ret@127.0.0.1:1/shop":          "at 127.0.0.1:1: ",
		"mongodb://ada:secret@?replicaSet=secret":         "at the address in MONGO_URI: ",
		"ada:secret@127.0.0.1:1":                          "at the address in MONGO_URI: ",
		"mongodb://127.0.0.1:1,127.0.0.2:1/?ssl=nonsense": "at 127.0.0.1:1,127.0.0.2:1: ",
		"mongodb://ada:secret@[::1]:1/?ssl=nonsense":      "at [::1]:1: ",
		"mongodb://ada:p@secret@127.0.0.1:1":              "at the address in MONGO_URI: ",
		"mongodb://ada:secret":                            "at the address in MONGO_URI: ",
		"mongodb://127.0.0.1:1/?tlsCertificateKeyFile=/key.pem&tlsCertificateKeyFilePassword=p@secret": "at the address in MONGO_URI: ",
		"mongodb://ada:pass@127.0.0.1:1/?ssl=nonsense&tlsCertificateKeyFilePassword=p@secret":          "at the address in MONGO_URI: ",
	} {
		_, err := mongo.NewDatabase(address, "shop")
		if !errors.Is(err, mongo.ErrUnreachable) || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "sec") {
			t.Errorf("%s: %v", address, err)
		}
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
