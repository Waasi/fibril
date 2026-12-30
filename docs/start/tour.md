---
description: A short look at the files behind one page, from the route to the view.
---

# What was generated

This is what `fibril g handler orders index show` added to the project `demo`, in the order a request passes through it.

## The route

`routers/orders/routes.go` says which address runs which action, which formats it answers in and who may use it:

<<< @/snippets/demo/routers/orders/routes.go

It's yours once it's created: later commands print the lines to add instead of changing it.

## The handler

Each action has a file. `handlers/orders/index.go` gets the data and answers in the format that was asked for:

<<< @/snippets/demo/handlers/orders/index.go

`handlers/orders/types.go` lists the actions, and `new.go` connects them with their [dependencies](/concepts/dependencies):

<<< @/snippets/demo/handlers/orders/types.go

## The views

`views/orders/types.go` describes the data, and there is one file per format:

<<< @/snippets/demo/views/orders/types.go

<<< @/snippets/demo/views/orders/json.go

<<< @/snippets/demo/views/orders/html.templ

## The test

`handlers/orders/index_test.go` sends requests to the whole app:

<<< @/snippets/demo/handlers/orders/index_test.go

`make lint` fails if an action has no test.

Next, see the whole [project layout](/concepts/layout).
