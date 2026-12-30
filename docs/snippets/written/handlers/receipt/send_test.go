package receipt_test

import (
	"testing"

	"github.com/waasi/fibril/pkgs/conventions/conventionstest"
	"github.com/waasi/fibril/pkgs/data/datatest"
	"github.com/waasi/fibril/pkgs/mail/mailtest"

	"shop/pkgs/models/invoices/invoicestest"
	"shop/pkgs/models/users"
	"shop/routers"
	"shop/types/typestest"
)

func TestSend(t *testing.T) {
	mailer := mailtest.New()
	deps := typestest.NewDeps()
	deps.Mailer = mailer
	user := datatest.Seed(t, deps.Models.Users(), users.User{Email: "ada@example.com"})[0]
	deps = typestest.SignInAs(deps, user)
	invoice := datatest.Seed(t, deps.Models.Invoices(), invoicestest.New())[0]
	app := conventionstest.New(t, routers.NewApp(deps))
	app.Send("POST", "/receipts/"+invoice.ID.String()+"/send", conventionstest.JSON).Expect(204)
	if sent := mailer.Sent(); len(sent) != 1 || sent[0].To != user.Email {
		t.Errorf("sent %+v", sent)
	}
	app.Send("POST", "/receipts/65a000000000000000000001/send", conventionstest.JSON).Expect(404)
}

func TestSendAsksForAUser(t *testing.T) {
	app := conventionstest.New(t, routers.NewApp(typestest.NewDeps()))
	app.Send("POST", "/receipts/65a000000000000000000001/send", conventionstest.JSON).Expect(401)
}
