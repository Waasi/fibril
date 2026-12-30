---
description: Which route each action gets, how to change it, and how a route says who may use it.
---

# Routes and access

## The route of an action

| Action | Route |
|---|---|
| `list_users`, `index` | `GET /users` |
| `get_user`, `show` | `GET /users/:id` |
| `create_user`, `create` | `POST /users` |
| `update_user`, `update` | `PUT /users/:id` |
| `delete_user`, `delete` | `DELETE /users/:id` |
| anything else, such as `archive` | `POST /users/:id/archive` |

Set another route for a single action with `--route`:

```sh
fibril g handler user search --route "GET /users/search"
```

`routes.go` belongs to you once it's created. If you add an action to a resource that exists, the command prints the line to add instead of editing the file.

`fibril routes` lists every route the app serves.

## Who may use a route

Every generated route says who may use it. `conventions.Public` means everyone. In `routes.go`, it's on the `app.Use` line that covers the resource, or on the route itself if no such line does:

<<< @/snippets/demo/routers/orders/routes.go

In a project with [sign-in](/guides/sign-in), new routes have `RequireUser` instead, for signed-in people:

<<< @/snippets/members/routers/payment/routes.go

`make lint` reports a route that says neither.

## Public routes that change data

Once a project has sign-in, `make lint` also reports public routes that change data, unless `publicWrites` in `fibril.json` lists them. `fibril g auth` lists its own routes, and you add yours:

<<< @/snippets/members/fibril.json

Each entry is a method and the path as `routes.go` declares it, such as `POST /webhooks/stripe` or `PUT /shared/:id`. `make lint` also reports entries that no public route uses.
