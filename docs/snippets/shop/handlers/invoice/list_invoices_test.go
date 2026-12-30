package invoice_test

import (
	"testing"

	"github.com/waasi/fibril/pkgs/conventions/conventionstest"
	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/datatest"

	"shop/pkgs/models/invoices"
	"shop/pkgs/models/invoices/invoicestest"
	"shop/routers"
	"shop/types/typestest"
)

func TestListInvoices(t *testing.T) {
	deps := typestest.NewDeps()
	app := conventionstest.New(t, routers.NewApp(deps))
	app.Get("/invoices", conventionstest.HTML).Expect(200).Shows("No invoices yet")
	for range data.DefaultPageSize + 1 {
		datatest.Seed(t, deps.Models.Invoices(), invoicestest.New())
	}
	app.Get("/invoices", conventionstest.HTML).Expect(200).Shows("Invoices", "Sample title", "1 to 25 of 26")
	app.Get("/invoices?page=2", conventionstest.HTML).Expect(200).Shows("26 to 26 of 26")
	var page data.Page[invoices.Invoice]
	app.Get("/invoices?page=2", conventionstest.JSON).Expect(200).Decode(&page)
	if len(page.Items) != 1 || page.Total != 26 || page.HasMore {
		t.Errorf("second page: %+v", page)
	}
	app.Get("/invoices", "image/png").Expect(406)
}
