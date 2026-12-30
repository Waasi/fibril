---
description: Add a model with a database store, and pages to list, show, create, edit and delete its records.
---

# Models and pages

Models need a project with a database, `fibril new shop --db mongo`. Without one, the model, migration and `db:` commands explain how to create it.

```sh
fibril g resource company name:string!
fibril g resource invoice title:string! total:int company:ref 'notes:text?'
fibril db:migrate
```

`fibril g resource` adds the model, its store and its pages. `fibril g model` adds the first two only. [Field types](/reference/fields) lists the types you can use.

## The model

`pkgs/models/invoices/types.go` is a plain struct. The `validate` tags are the rules a form or JSON has to follow:

<<< @/snippets/shop/pkgs/models/invoices/types.go

`data.Record` adds the ID and the times it was created and updated.

## The store

`pkgs/mongo/invoices.go` saves and finds invoices, and creates the indexes:

<<< @/snippets/shop/pkgs/mongo/invoices.go

Handlers reach it as `deps.Models.Invoices()`, never through the driver. See [Queries](/guides/queries).

`fibril db:migrate` creates missing indexes. Run it after you add a model.

## Change a model

If you haven't edited its files, run the command again with all the fields and `--force`. Look at what it would replace first:

```sh
fibril g resource invoice title:string! total:int due:time --force --dry-run
fibril g resource invoice title:string! total:int due:time --force
```

`--force` also replaces the files you edited, so commit before you use it. Without it, the command stops and changes nothing.

If you have edited them, change the struct in `types.go` yourself, then the resource's views and tests.

## Remove a model

`fibril d resource invoice` removes the model and its pages, but not its data.
