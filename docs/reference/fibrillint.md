---
description: The rules fibrillint checks, with an example of each problem, its message and how to fix it.
---

# fibrillint rules

`make lint` runs `go tool fibrillint ./...`, which checks that the project keeps its structure. It needs no flags. To run a single rule, name it: `go tool fibrillint -access ./...`.

Every message says how to fix the problem. The examples below are checked in a real project, and the messages are the ones it printed.

## access

Every route says who may use it, and public routes that change data are listed in `fibril.json`. See [Routes and access](/guides/routes).

<<< @/snippets/rules/access/wrong/routers/orders/routes.go

<<< @/snippets/rules/access/message.txt

Do this instead:

<<< @/snippets/demo/routers/orders/routes.go

## fiberimports

Only handlers, middlewares, routers and `cmd/` import Fiber, so the rest of the code can be used and tested without a request.

<<< @/snippets/rules/fiberimports/wrong/pkgs/pricing/total.go

<<< @/snippets/rules/fiberimports/message.txt

Do this instead:

<<< @/snippets/rules/fiberimports/right/pkgs/pricing/total.go

## handlershape

Resource structs in `handlers/` and `middlewares/` have one `fiber.Handler` field per action, and `New` sets them all.

<<< @/snippets/rules/handlershape/wrong/handlers/orders/new.go

<<< @/snippets/rules/handlershape/message.txt

Do this instead:

<<< @/snippets/demo/handlers/orders/new.go

## layout

Packages are in the right folder and only import the layers they may. [Project layout](/concepts/layout) shows the folders.

<<< @/snippets/rules/layout/wrong/services/pricing.go

<<< @/snippets/rules/layout/message.txt

Do this instead:

<<< @/snippets/rules/layout/right/pkgs/pricing/total.go

## puremodels

Models in `pkgs/models/` are plain data, with no database drivers or adapters.

<<< @/snippets/rules/puremodels/wrong/pkgs/models/order/types.go

<<< @/snippets/rules/puremodels/message.txt

Do this instead:

<<< @/snippets/rules/puremodels/right/pkgs/models/order/types.go

## pureviews

Views take data and return output. They don't use Fiber, implementations or `Deps`.

<<< @/snippets/rules/pureviews/wrong/views/orders/link.go

<<< @/snippets/rules/pureviews/message.txt

Do this instead:

<<< @/snippets/rules/pureviews/right/views/orders/link.go

## routed

Every handler has a route.

<<< @/snippets/rules/routed/wrong/routers/orders/routes.go

<<< @/snippets/rules/routed/message.txt

Do this instead:

<<< @/snippets/demo/routers/orders/routes.go

## routershape

Router packages define a router struct and a `New` that builds it from `Handlers` and `Middlewares`.

<<< @/snippets/rules/routershape/wrong/routers/status/routes.go

<<< @/snippets/rules/routershape/message.txt

Give the router the shape that the others have, here in `types.go` and `new.go`:

<<< @/snippets/demo/routers/orders/types.go

<<< @/snippets/demo/routers/orders/new.go

## storageimports

Handlers, middlewares, routers and views don't import storage providers. They use `deps.Storage`, so `STORAGE` can switch providers without code changes.

<<< @/snippets/rules/storageimports/wrong/handlers/orders/exports.go

<<< @/snippets/rules/storageimports/message.txt

Do this instead:

<<< @/snippets/rules/storageimports/right/handlers/orders/exports.go

## tested

Every action of a handler has a test with its name, such as `TestShow`. The name can go on, as in `TestShowAsJSON`.

<<< @/snippets/rules/tested/wrong/handlers/orders/show_test.go

<<< @/snippets/rules/tested/message.txt

Do this instead:

<<< @/snippets/demo/handlers/orders/show_test.go

## values

`Deps`, `Handlers`, `Middlewares`, `Routers` and resource structs hold values, not pointers.

<<< @/snippets/rules/values/wrong/types/types.go

<<< @/snippets/rules/values/message.txt

Do this instead:

<<< @/snippets/rules/values/right/types/types.go

## viewformats

Every format an action renders comes from a view function of its resource.

<<< @/snippets/rules/viewformats/wrong/handlers/orders/index.go

<<< @/snippets/rules/viewformats/message.txt

Do this instead:

<<< @/snippets/demo/handlers/orders/index.go
