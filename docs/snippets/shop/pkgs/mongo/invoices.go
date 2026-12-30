package mongo

import (
	"context"

	"github.com/waasi/fibril/pkgs/data/mongo"

	"shop/pkgs/models/invoices"
)

type InvoiceStore struct {
	mongo.Store[invoices.Invoice, *invoices.Invoice]
}

func NewInvoiceStore(database mongo.Database) InvoiceStore {
	return InvoiceStore{mongo.NewStore[invoices.Invoice](database, "invoices")}
}

func (store InvoiceStore) CreateIndexes(ctx context.Context) error {
	return store.EnsureIndexes(ctx, "companyId")
}
