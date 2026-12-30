---
description: Change data that is already in the database, and undo a change.
---

# Migrations

MongoDB doesn't need a migration for a new field. Write one to change data that is already there:

```sh
fibril g migration add_currency_to_invoices
```

It adds a file to `pkgs/db/migrations/` with two functions: `Up` makes the change, and `Down` undoes it.

```sh
fibril db:status
fibril db:migrate
fibril db:rollback
```

`fibril db:migrate` applies the pending migrations and creates missing indexes. `fibril db:rollback 2` undoes the last two.

A migration that fails isn't recorded, so the next `db:migrate` tries it again. Write it so that it can run twice. One without `Down` can't be rolled back.

Add `--dry-run` to see which migrations would run.
