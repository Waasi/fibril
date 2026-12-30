package invoice_test

import (
	"net/url"
	"testing"

	"github.com/waasi/fibril/pkgs/conventions/conventionstest"
	"github.com/waasi/fibril/pkgs/data/datatest"

	"shop/pkgs/models/invoices/invoicestest"
	"shop/routers"
	"shop/types/typestest"
)

func TestInvoicePages(t *testing.T) {
	deps := typestest.NewDeps()
	app := conventionstest.New(t, routers.NewApp(deps))
	saved := datatest.Seed(t, deps.Models.Invoices(), invoicestest.New())[0]
	app.Get("/invoices/"+saved.ID.String(), conventionstest.HTML).Expect(200).Shows(saved.Title)
	app.SubmitForm("/invoices", url.Values{"title": {""}}).Expect(422).Shows("Title is required")
}
