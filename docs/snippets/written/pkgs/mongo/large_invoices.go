package mongo

import (
	"context"

	"github.com/waasi/fibril/pkgs/data"

	"shop/pkgs/models/invoices"
)

func (store InvoiceStore) LargerThan(ctx context.Context, total int) ([]invoices.Invoice, error) {
	page, err := store.Find(ctx, data.Where(data.GreaterThan("total", total)).SortByDescending("total"))
	return page.Items, err
}
