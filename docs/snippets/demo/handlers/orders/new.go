package orders

import "demo/types"

func New(deps types.Deps) OrdersHandler {
	return OrdersHandler{
		Index: index(deps),
		Show:  show(deps),
	}
}
