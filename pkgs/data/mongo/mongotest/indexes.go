package mongotest

import (
	"testing"

	driver "go.mongodb.org/mongo-driver/v2/mongo"
)

func ExpectIndexes(t testing.TB, collection *driver.Collection, fields ...string) {
	t.Helper()
	specifications, err := collection.Indexes().ListSpecifications(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	indexed := map[string]bool{}
	for _, specification := range specifications {
		if keys, err := specification.KeysDocument.Elements(); err == nil && len(keys) > 0 {
			indexed[keys[0].Key()] = true
		}
	}
	for _, field := range fields {
		if !indexed[field] {
			t.Errorf("%s has no index on %s", collection.Name(), field)
		}
	}
}
