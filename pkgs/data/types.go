package data

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"github.com/waasi/fibril/pkgs/models"
)

type Store[T any] interface {
	Create(ctx context.Context, document T) (T, error)
	Find(ctx context.Context, query Query) (Page[T], error)
	FindOne(ctx context.Context, query Query) (T, error)
	FindByID(ctx context.Context, id ID) (T, error)
	Count(ctx context.Context, query Query) (int64, error)
	UpdateByID(ctx context.Context, id ID, document T) (T, error)
	DeleteByID(ctx context.Context, id ID) error
}

type Model[T any] interface {
	*T
	Base() *Record
}

type Record struct {
	ID        ID        `json:"id" bson:"_id,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

type ID = models.ID

type File = models.StoredFile

type Decimal struct {
	value decimal.Decimal
}

type Operator int

type Condition struct {
	Operator   Operator
	Field      string
	Value      any
	Conditions []Condition
}

type Order struct {
	Field      string
	Descending bool
}

type Query struct {
	Conditions []Condition
	Orders     []Order
	PageNumber int
	PageLimit  int
}

type Page[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
	HasMore  bool  `json:"hasMore"`
}

type invalidID struct{}

type FieldErrors map[string]string

type refusedValues struct {
	fields FieldErrors
	causes []error
}

type explainedError interface {
	error
	FieldErrors() map[string]string
}
