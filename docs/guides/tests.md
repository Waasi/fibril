---
description: The tests fibril writes, and the packages that help you write more.
---

# Tests

`fibril g handler`, `fibril g resource` and `fibril g model` also write tests, which you can change. Pass `--skip-tests` to leave them out.

- **Handlers:** they send requests to the whole app and check the status of every format. For a resource, they also check its pages, forms, errors and notices. They use in-memory stores, so they need no database.
- **Models:** they check that valid records pass and that every rule reports its field.
- **Stores:** the tests in `pkgs/mongo/` need a database and are skipped without one. A [query of your own](/guides/queries#a-query-of-your-own) gets a skipped test to fill in.

`make verify` runs them all, those of the stores against throwaway databases. `make lint` fails when an action has no test.

## Write your own

<<< @/snippets/written/handlers/invoice/pages_test.go

- `conventionstest` sends requests as a browser on the same site would, and reads the answers.
- `datatest` has the in-memory store, which passes the same tests as the MongoDB one.
- `typestest`, in your project, builds the dependencies.
- `invoicestest`, next to the model, builds a valid invoice.

## Sign-in

Save a user and pass it to `SignInAs`. This test also reads the [email](/guides/emails) that was sent:

<<< @/snippets/written/handlers/receipt/send_test.go
