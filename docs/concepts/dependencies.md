---
description: How handlers reach the database, emails and other services through the Deps struct.
---

# Dependencies

Everything a handler needs from outside, such as the database or a service that sends emails, is a field of `Deps` in `types/types.go`:

<<< @/snippets/shop/types/types.go

The fields are interfaces, so handlers don't know which implementation they use. `cmd/server/main.go` chooses it, in one place:

<<< @/snippets/shop/cmd/server/main.go

Each handler gets `Deps` when the app starts, and passes it to its actions:

<<< @/snippets/shop/handlers/invoice/new.go

## Add a dependency

1. Declare an interface with the methods you need in `types/`, and add it to `Deps`.
2. Write the implementation in a package under `pkgs/`.
3. Set the field in `cmd/server/main.go`.
4. Set a replacement for tests in `types/typestest/deps.go`:

<<< @/snippets/shop/types/typestest/deps.go

`Deps` holds values, not pointers. [fibrillint](/reference/fibrillint#values) checks that.
