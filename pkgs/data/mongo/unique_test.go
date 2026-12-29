package mongo_test

import (
	"encoding/json"
	"errors"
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

type kind string

type code string

type digest []byte

type codes []string

type address struct {
	City string `json:"city" bson:"city"`
	Zone int    `json:"zone" bson:"zone"`
}

type sample struct {
	data.Record  `bson:",inline"`
	Text         string            `json:"text" bson:"text"`
	Kind         kind              `json:"kind" bson:"kind"`
	Company      data.ID           `json:"company" bson:"company"`
	Count        int               `json:"count"`
	Zero         int               `json:"zero" bson:"zero"`
	Large        int64             `json:"large" bson:"large"`
	Small        uint8             `json:"small" bson:"small"`
	Fraction     float64           `json:"fraction" bson:"fraction"`
	Amount       data.Decimal      `json:"amount" bson:"amount"`
	Day          time.Time         `json:"day" bson:"day"`
	Never        time.Time         `json:"never" bson:"never"`
	OptionalText *string           `json:"optionalText" bson:"optionalText"`
	OptionalDay  *time.Time        `json:"optionalDay" bson:"optionalDay,omitempty"`
	IsDone       bool              `json:"isDone" bson:"isDone"`
	Bytes        []byte            `json:"bytes" bson:"bytes"`
	Tags         []string          `json:"tags" bson:"tags"`
	Anything     any               `json:"anything" bson:"anything"`
	Code         code              `json:"code" bson:"code"`
	Address      address           `json:"address" bson:"address"`
	Stops        []address         `json:"stops" bson:"stops"`
	Labels       map[string]string `json:"labels" bson:"labels"`
	OptionalDone *bool             `json:"optionalDone" bson:"optionalDone"`
	OptionalHome *address          `json:"optionalHome" bson:"optionalHome"`
	Digest       digest            `json:"digest" bson:"digest"`
	Key          *[2]byte          `json:"key" bson:"key"`
	Moment       bson.DateTime     `json:"moment" bson:"moment"`
	Number       json.Number       `json:"number" bson:"number"`
	Companies    []data.ID         `json:"companies" bson:"companies"`
	Codes        codes             `json:"codes" bson:"codes"`
}

var (
	searchable  = []string{"text", "kind", "company", "count", "large", "small", "fraction", "amount", "day", "optionalText", "optionalDay", "address.city", "address.zone", "moment", "tags", "stops.city", "companies"}
	otherFields = []string{"isDone", "bytes", "anything", "code", "address", "codes", "labels.color", "optionalDone", "optionalHome", "optionalHome.zone", "digest", "key", "number"}
)

func (code) MarshalBSONValue() (byte, []byte, error) {
	kind, content, err := bson.MarshalValue(int32(7))
	return byte(kind), content, err
}

func (*code) UnmarshalBSONValue(byte, []byte) error { return nil }

func (codes) MarshalBSONValue() (byte, []byte, error) { return code("").MarshalBSONValue() }

func (*codes) UnmarshalBSONValue(byte, []byte) error { return nil }

func TestUniqueIndexesRefuseRepeatedValues(t *testing.T) {
	store := open(t)
	if err := errors.Join(store.EnsureUniqueIndexes(t.Context()), store.EnsureUniqueIndexes(t.Context(), "title"), store.EnsureUniqueIndexes(t.Context(), "title")); err != nil {
		t.Fatal(err)
	}
	seed(t, store, invoice{Title: "one"}, invoice{Title: "two"})
	if _, err := store.Create(t.Context(), invoice{Title: "one"}); !driver.IsDuplicateKeyError(err) {
		t.Errorf("got %v", err)
	}
}

func fullSample(t *testing.T) sample {
	t.Helper()
	amount, err := data.ParseDecimal("-12.50")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(1950, 1, 2, 0, 0, 0, 0, time.UTC)
	return sample{
		Text: "one", Kind: "one", Company: "65a000000000000000000001", Count: -7, Large: 1 << 40, Small: 3, Fraction: 1.5, Amount: amount, Day: day,
		OptionalText: new("one"), OptionalDay: &day, IsDone: true, Bytes: []byte("one"), Tags: []string{"one"}, Anything: 7, Code: "7",
		Address: address{City: "Paris", Zone: 4}, Stops: []address{{City: "Rome"}}, Labels: map[string]string{"color": "red"},
		OptionalDone: new(false), OptionalHome: &address{City: "Oslo"}, Digest: digest("one"), Key: &[2]byte{1, 2}, Moment: 7, Number: "12",
		Companies: []data.ID{"65a000000000000000000002"}, Codes: codes{"7"},
	}
}

func TestUniqueIndexesCoverEveryKindOfValue(t *testing.T) {
	document := fullSample(t)
	for _, field := range slices.Concat(searchable, otherFields, []string{"zero", "never"}) {
		store := mongo.NewStore[sample](mongotest.Database(t), "samples")
		if err := store.EnsureUniqueIndexes(t.Context(), field); err != nil {
			t.Fatalf("%s: %v", field, err)
		}
		if _, err := store.Create(t.Context(), document); err != nil {
			t.Fatalf("%s: %v", field, err)
		}
		if _, err := store.Create(t.Context(), document); !errors.Is(err, data.ErrDuplicate) {
			t.Errorf("%s: a repeated value got %v", field, err)
		}
	}
}

func TestUniqueIndexesOnlyCoverRecordsWithAValue(t *testing.T) {
	for _, field := range slices.Concat(searchable, otherFields, []string{"unknown"}) {
		store := mongo.NewStore[sample](mongotest.Database(t), "samples")
		if err := store.EnsureUniqueIndexes(t.Context(), field); err != nil {
			t.Fatal(err)
		}
		parent, child, isNested := strings.Cut(field, ".")
		for name, document := range map[string]bson.D{"missing": {}, "null": {{Key: field, Value: nil}}} {
			if isNested {
				document = bson.D{{Key: parent, Value: map[string]bson.D{"missing": {}, "null": {{Key: child, Value: nil}}}[name]}}
			}
			for range 2 {
				if _, err := store.Collection().InsertOne(t.Context(), document); err != nil {
					t.Errorf("%s that is %s: got %v", field, name, err)
				}
			}
		}
	}
}

func TestUniqueIndexesIgnoreListsWithoutAText(t *testing.T) {
	store := mongo.NewStore[sample](mongotest.Database(t), "samples")
	if err := store.EnsureUniqueIndexes(t.Context(), "tags"); err != nil {
		t.Fatal(err)
	}
	for _, tags := range [][]string{nil, {}, {""}} {
		for range 2 {
			if _, err := store.Create(t.Context(), sample{Tags: tags, Number: "0"}); err != nil {
				t.Errorf("%q: got %v", tags, err)
			}
		}
	}
}

func TestSearchesUseUniqueIndexes(t *testing.T) {
	store := mongo.NewStore[sample](mongotest.Database(t), "samples")
	if err := store.EnsureUniqueIndexes(t.Context(), searchable...); err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(t.Context(), fullSample(t))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := store.Collection().FindOne(t.Context(), bson.D{{Key: "_id", Value: created.ID}}).Raw()
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range searchable {
		value := stored.Lookup(strings.Split(strings.Replace(field, "stops.", "stops.0.", 1), ".")...)
		if entries, isList := value.ArrayOK(); isList {
			value = entries.Index(0)
		}
		search := bson.D{{Key: "find", Value: "samples"}, {Key: "filter", Value: bson.D{{Key: field, Value: value}}}}
		plan, err := store.Collection().Database().RunCommand(t.Context(), bson.D{{Key: "explain", Value: search}}).Raw()
		if err != nil || !strings.Contains(plan.String(), "IXSCAN") {
			t.Errorf("%s: the search doesn't use the index: %s, %v", field, plan, err)
		}
	}
}

func TestUniqueIndexesIgnoreMissingAndEmptyValues(t *testing.T) {
	store := open(t)
	if err := store.EnsureUniqueIndexes(t.Context(), "title"); err != nil {
		t.Fatal(err)
	}
	seed(t, store, invoice{Title: "one"})
	for name, document := range map[string]bson.D{"missing": {}, "null": {{Key: "title", Value: nil}}, "empty": {{Key: "title", Value: ""}}} {
		for range 2 {
			if _, err := store.Collection().InsertOne(t.Context(), document); err != nil {
				t.Errorf("a value that is %s: got %v", name, err)
			}
		}
	}
}
