---
description: Add sign-in with an email and a password, and protect routes with it.
---

# Sign-in

People can sign in with an email and a password, which this page is about, or [with Clerk](/guides/clerk). A project uses one of the two at a time, and can [switch](/guides/switch-sign-in).

```sh
fibril g auth --provider password
fibril db:migrate
```

This adds `/sign-up`, `/sign-in`, `/sign-out`, `/forgot-password` and `/reset-password` to a project with a database: pages if `fibril.json` lists `html`, and [endpoints for apps](/guides/sign-in-apps) if it lists `json`. It uses your `User` model if it has an `Email`, and generates one otherwise.

## Protect routes

From then on, `fibril g resource` and `fibril g handler` keep signed-out visitors away from the routes they add. Signed-out visitors are sent to `/sign-in` and come back afterwards. JSON requests get a 401.

Routes you already had don't change. The command lists the files where anyone can still change data, or where it can't tell, unless `publicWrites` has those routes. To protect a route, use `RequireUser` in its `routes.go`, on the `app.Use` line or before the handler:

<<< @/snippets/members/routers/payment/routes.go

To open a new route to everyone, replace `RequireUser` with `conventions.Public`, and remove its `Unauthenticated` test. If it changes data, [add it to `publicWrites`](/guides/routes#public-routes-that-change-data) too.

## Who is signed in

In a handler, `conventions.CurrentUser` returns the signed-in user, and `false` if there is none:

<<< @/snippets/written/handlers/receipt/send.go

## In tests

- `typestest.NewDeps()` signs nobody in.
- `typestest.NewSignedInDeps()` signs every request in.
- `typestest.SignInAs(deps, user)` does it as a user you saved. [Tests](/guides/tests#sign-in) has an example.

## Before production

Set `APP_URL` to the address of the app, and `TRUSTED_PROXIES` if it's behind a proxy. See [Environment variables](/reference/settings#sign-in-with-a-password).

`middlewares/ratelimit/new.go` limits how often someone can try:

<<< @/snippets/members/middlewares/ratelimit/new.go

The limits are kept in memory, so each server counts its own requests.
