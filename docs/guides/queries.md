---
description: Find records with conditions, order and pages, and add a query of your own to a store.
---

# Queries

Every model has the same methods: `Create`, `Find`, `FindOne`, `FindByID`, `Count`, `UpdateByID` and `DeleteByID`.

`Find` takes conditions, an order and a page. Fields have the names they have in the database:

<<< @/snippets/written/handlers/report/index.go#query

The conditions are `Equal`, `NotEqual`, `GreaterThan`, `LessThan` and `In`. Join them with `And` and `Or`. `page.Items` has the records of this page, `page.HasMore` says if there is another one, and `page.Total` how many records there are in all pages.

A page has 25 records. Choose another number with `PageSize`, such as `query.PageSize(100)`.

`FindByID` and `FindOne` return `data.ErrNotFound` if there is no such record. Return it from a handler, and the app answers with a 404.

## A query of your own

1. Declare `Store` in the model's package, with the methods every store has and yours:

   <<< @/snippets/written/pkgs/models/invoices/store.go

2. Write the method on the store in `pkgs/mongo/`:

   <<< @/snippets/written/pkgs/mongo/large_invoices.go

3. Run `make generate`. It adds the method to `deps.Models.Invoices()`, and a skipped test for you to fill in.

For what a query can't express, `store.Aggregate` takes a MongoDB pipeline, and `store.Collection()` returns the driver's collection.
