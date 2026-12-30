package invoices

import (
	"context"

	"github.com/waasi/fibril/pkgs/data"
)

type Store interface {
	data.Store[Invoice]
	LargerThan(ctx context.Context, total int) ([]Invoice, error)
}
