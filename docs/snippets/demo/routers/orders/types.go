package orders

import (
	"demo/handlers"
	"demo/middlewares"
)

type OrdersRouter struct {
	handlers    handlers.Handlers
	middlewares middlewares.Middlewares
}
