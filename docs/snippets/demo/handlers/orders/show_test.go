package orders_test

import (
	"testing"

	"github.com/waasi/fibril/pkgs/conventions/conventionstest"

	"demo/routers"
	"demo/types/typestest"
)

func TestShow(t *testing.T) {
	app := conventionstest.New(t, routers.NewApp(typestest.NewDeps()))
	app.Send("GET", "/orders/1", conventionstest.HTML).Expect(200)
	app.Send("GET", "/orders/1", conventionstest.JSON).Expect(200)
	app.Send("GET", "/orders/1", "image/png").Expect(406)
}
