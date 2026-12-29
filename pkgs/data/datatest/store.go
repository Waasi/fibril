package datatest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/documents"
)

func Seed[T any](t testing.TB, store data.Store[T], records ...T) []T {
	t.Helper()
	created := make([]T, 0, len(records))
	for _, record := range records {
		saved, err := store.Create(t.Context(), record)
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		created = append(created, saved)
	}
	return created
}

func (store Store[T, PT]) Create(ctx context.Context, document T) (T, error) {
	var none T
	if err := documents.Validate(document); err != nil {
		return none, err
	}
	base := PT(&document).Base()
	if base.ID.IsZero() {
		base.ID = data.ID(bson.NewObjectID().Hex())
	}
	base.StampCreated(time.Now())
	content, err := encode(ctx, document)
	if err != nil {
		return none, err
	}
	store.contents.mutex.Lock()
	defer store.contents.mutex.Unlock()
	if _, exists := store.contents.documents[keyOf(base.ID)]; exists {
		return none, fmt.Errorf("%w: %s", data.ErrDuplicate, base.ID)
	}
	store.contents.documents[keyOf(base.ID)] = content
	return document, nil
}

func (store Store[T, PT]) Find(ctx context.Context, query data.Query) (data.Page[T], error) {
	found, err := store.matching(ctx, query)
	if err != nil {
		return data.Page[T]{}, err
	}
	total := int64(len(found))
	offset, limit := query.Window()
	start := min(offset, total)
	var items []T
	for _, content := range found[start:min(start+limit, total)] {
		document, err := decode[T](content)
		if err != nil {
			return data.Page[T]{}, err
		}
		items = append(items, document)
	}
	return data.NewPage(items, total, query), nil
}

func (store Store[T, PT]) FindOne(ctx context.Context, query data.Query) (T, error) {
	var none T
	found, err := store.matching(ctx, query)
	if err != nil {
		return none, err
	}
	if len(found) == 0 {
		return none, data.ErrNotFound
	}
	return decode[T](found[0])
}

func (store Store[T, PT]) FindByID(ctx context.Context, id data.ID) (T, error) {
	var none T
	if err := checkID(ctx, id); err != nil {
		return none, err
	}
	store.contents.mutex.RLock()
	defer store.contents.mutex.RUnlock()
	content, exists := store.contents.documents[keyOf(id)]
	if !exists {
		return none, data.ErrNotFound
	}
	return decode[T](content)
}

func (store Store[T, PT]) Count(ctx context.Context, query data.Query) (int64, error) {
	found, err := store.matching(ctx, data.Query{Conditions: query.Conditions})
	return int64(len(found)), err
}

func (store Store[T, PT]) UpdateByID(ctx context.Context, id data.ID, document T) (T, error) {
	var none T
	if err := checkID(ctx, id); err != nil {
		return none, err
	}
	if err := documents.Validate(document); err != nil {
		return none, err
	}
	store.contents.mutex.Lock()
	defer store.contents.mutex.Unlock()
	content, exists := store.contents.documents[keyOf(id)]
	if !exists {
		return none, data.ErrNotFound
	}
	current, err := decode[T](content)
	if err != nil {
		return none, err
	}
	base := PT(&document).Base()
	base.ID, base.CreatedAt = PT(&current).Base().ID, PT(&current).Base().CreatedAt
	base.StampUpdated(time.Now())
	updated, err := encode(ctx, document)
	if err != nil {
		return none, err
	}
	store.contents.documents[keyOf(id)] = updated
	return decode[T](updated)
}

func (store Store[T, PT]) DeleteByID(ctx context.Context, id data.ID) error {
	if err := checkID(ctx, id); err != nil {
		return err
	}
	store.contents.mutex.Lock()
	defer store.contents.mutex.Unlock()
	if _, exists := store.contents.documents[keyOf(id)]; !exists {
		return data.ErrNotFound
	}
	delete(store.contents.documents, keyOf(id))
	return nil
}

func (store Store[T, PT]) matching(ctx context.Context, query data.Query) ([]bson.Raw, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	matches, err := compile(data.And(query.Conditions...))
	if err != nil {
		return nil, err
	}
	keys, err := sortKeysOf(query)
	if err != nil {
		return nil, err
	}
	store.contents.mutex.RLock()
	defer store.contents.mutex.RUnlock()
	var found []bson.Raw
	for _, content := range store.contents.documents {
		if matches(content) {
			found = append(found, content)
		}
	}
	slices.SortFunc(found, func(left, right bson.Raw) int { return compareDocuments(left, right, keys) })
	return found, nil
}

func keyOf(id data.ID) data.ID {
	return data.ID(strings.ToLower(id.String()))
}

func checkID(ctx context.Context, id data.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := documents.ObjectID(id)
	return err
}

func encode(ctx context.Context, document any) (bson.Raw, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return documents.Encode(document)
}

func decode[T any](content bson.Raw) (T, error) {
	var document T
	err := documents.Decode(content, &document)
	return document, err
}
