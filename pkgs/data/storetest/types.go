package storetest

import (
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/models/auth"
)

type Open func(t *testing.T) data.Store[Invoice]

type OpenPasswords func(t *testing.T) auth.Passwords

type OpenResetTokens func(t *testing.T) auth.ResetTokens

type OpenSessions func(t *testing.T, settings auth.Settings) auth.Sessions

type Line struct {
	ProductID data.ID      `json:"productId" bson:"productId"`
	Quantity  int          `json:"quantity" bson:"quantity"`
	Price     data.Decimal `json:"price" bson:"price"`
}

type Invoice struct {
	data.Record `bson:",inline"`
	Title       string         `json:"title" bson:"title" validate:"required"`
	Total       int            `json:"total" bson:"total"`
	Rate        float64        `json:"rate" bson:"rate"`
	Paid        bool           `json:"paid" bson:"paid"`
	Amount      data.Decimal   `json:"amount" bson:"amount"`
	CompanyID   data.ID        `json:"companyId" bson:"companyId"`
	Notes       *string        `json:"notes" bson:"notes,omitempty"`
	DueAt       *time.Time     `json:"dueAt" bson:"dueAt,omitempty"`
	Discount    *data.Decimal  `json:"discount" bson:"discount,omitempty"`
	Tags        []string       `json:"tags" bson:"tags,omitempty"`
	Lines       []Line         `json:"lines" bson:"lines,omitempty" validate:"dive"`
	Extra       map[string]any `json:"extra" bson:"extra,omitempty"`
	Receipt     *data.File     `json:"receipt" bson:"receipt,omitempty"`
}
