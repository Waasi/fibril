package invoices

import "github.com/waasi/fibril/pkgs/data"

type Invoice struct {
	data.Record `bson:",inline"`
	Title       string  `json:"title" bson:"title" validate:"required"`
	Total       int     `json:"total" bson:"total"`
	CompanyID   data.ID `json:"companyId" bson:"companyId"`
	Notes       *string `json:"notes" bson:"notes,omitempty"`
}
