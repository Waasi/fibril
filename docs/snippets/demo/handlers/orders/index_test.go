package orders_test

import (
	"testing"

	"github.com/waasi/fibril/pkgs/conventions/conventionstest"

	"demo/routers"
	"demo/types/typestest"
)

func TestIndex(t *testing.T) {
	app := conventionstest.New(t, routers.NewApp(typestest.NewDeps()))
	app.Send("GET", "/orders", conventionstest.HTML).Expect(200)
	app.Send("GET", "/orders", conventionstest.JSON).Expect(200)
	app.Send("GET", "/orders", "image/png").Expect(406)
}
