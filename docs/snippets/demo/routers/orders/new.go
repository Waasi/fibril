package orders

import (
	"demo/handlers"
	"demo/middlewares"
)

func New(handlers handlers.Handlers, middlewares middlewares.Middlewares) OrdersRouter {
	return OrdersRouter{handlers: handlers, middlewares: middlewares}
}
