package mongo

import (
	"context"

	"github.com/waasi/fibril/pkgs/data"

	"shop/pkgs/models/invoices"
)

func (store InvoiceStore) LargerThan(ctx context.Context, total, page int) (data.Page[invoices.Invoice], error) {
	return store.Find(ctx, data.Where(data.GreaterThan("total", total)).SortByDescending("total").Page(page))
}
