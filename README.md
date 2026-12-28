<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/fibril-lockup-dark.svg">
    <img src="assets/fibril-lockup.svg" alt="fibril" width="240">
  </picture>
</h1>

A Rails-style command line for [Fiber](https://gofiber.io) v3 projects. It creates a project with a fixed structure, generates handlers, views, routes, models and migrations, and ships a linter that keeps the structure in place.

## Install

```sh
go install github.com/waasi/fibril/cmd/fibril@latest
fibril doctor
```

`fibril doctor` checks the other tools you need, Go and [golangci-lint](https://golangci-lint.run) v2, and shows how to install any that are missing. Each project pins the [Fiber CLI](https://github.com/gofiber/cli), templ and `fibrillint` in its `go.mod`, so there's nothing else to install.

## Quick start

```sh
fibril new demo
cd demo
fibril g handler orders index show
fibril server
```

`http://localhost:3000` shows a welcome page with the first commands to try. It's a normal resource, so `fibril d handler home` removes it. `http://localhost:3000/orders` answers in HTML or JSON, depending on the `Accept` header.

With a database, one command adds a model and its pages:

```sh
fibril new shop --db mongo
cd shop
docker compose up -d --wait
fibril g resource company name:string!
fibril g resource invoice title:string! total:int company:ref 'notes:text?'
fibril db:migrate
fibril server
```

`http://localhost:3000/invoices` lists, creates, edits and deletes invoices, and answers in JSON too.

## Commands

| Command | What it does | Example |
|---|---|---|
| `new` | Creates a project | `fibril new api --module github.com/acme/api --formats json` |
| `generate handler`, `g handler` | Adds a resource, or actions to an existing one | `fibril g handler user list_users get_user` |
| `generate resource`, `g resource` | Adds a model with pages to list, show, create, edit and delete it | `fibril g resource invoice title:string! company:ref` |
| `generate model`, `g model` | Adds a model, its store and its indexes | `fibril g model invoice title:string! total:int` |
| `generate migration`, `g migration` | Adds a migration | `fibril g migration add_currency` |
| `db:migrate` | Applies pending migrations and creates missing indexes | `fibril db:migrate` |
| `db:rollback` | Undoes the last migration, or the last few | `fibril db:rollback 2` |
| `db:status` | Lists applied and pending migrations | `fibril db:status` |
| `destroy handler`, `d handler` | Removes a resource, after asking | `fibril d handler user` |
| `destroy resource`, `destroy model` | Removes one, but not its data | `fibril d resource invoice` |
| `server`, `s` | Runs the app and restarts it on changes | `fibril server` |
| `routes` | Lists every route, its handler and middlewares | `fibril routes --json` |
| `lint` | Runs the project's `make lint` | `fibril lint` |
| `doctor` | Checks the tools | `fibril doctor` |
| `version` | Prints the version | `fibril version` |

`--dry-run` shows what `new`, `generate`, `destroy`, `db:migrate` and `db:rollback` would change. `--force` overwrites existing files and skips the confirmation. With `g resource` it also deletes generated files the resource no longer needs, unless you edited them, and lists your own files that may need changes.

### Routes

| Action | Route |
|---|---|
| `list_users`, `index` | `GET /users` |
| `get_user`, `show` | `GET /users/:id` |
| `create_user`, `create` | `POST /users` |
| `update_user`, `update` | `PUT /users/:id` |
| `delete_user`, `delete` | `DELETE /users/:id` |
| anything else, such as `archive` | `POST /users/:id/archive` |

Set another route for a single action with `--route "GET /users/search"`. `routes.go` belongs to you once it's created, so adding an action to an existing resource prints the route line instead of editing the file.

## Project layout

```
cmd/server/             builds Deps, Handlers, Middlewares and Routers, then serves
types/                  the Deps struct and its interfaces
handlers/<resource>/    one file per action
middlewares/<name>/     same shape as handlers
routers/<resource>/     routes.go
views/<resource>/       view data and one file per format
pkgs/                   implementations, models and utils
fibril.json             the project's view formats and database
fibril.lock.json        checksums that show which generated files were edited
```

The root `types.go` and `new.go` in `handlers/`, `middlewares/` and `routers/` are generated from the subfolders. Commit `fibril.json` and `fibril.lock.json`.

Projects created with v0.1.0 don't include the Fiber CLI. Run `go get -tool github.com/gofiber/cli/fiber@latest` in them, or install it globally.

## Databases

`fibril new <name> --db mongo` adds a data layer for MongoDB. Without `--db`, projects have no database, and the model, migration and `db:` commands explain how to create one that does.

```
types/models.go         the Models interface, one method per model (generated)
pkgs/models/<models>/   plain structs, with no database imports
pkgs/mongo/             one store per model, with its queries and indexes
pkgs/db/migrations/     one file per migration
cmd/migrate/            runs migrations for the db: commands
views/components/       the layout, form fields, pagination and messages
middlewares/crossorigin rejects changes sent from other sites
compose.yaml            a local MongoDB
.env                    MONGO_URI and MONGO_DB, not committed
```

Handlers use `deps.Models`, never the driver:

```go
query := data.Where(data.Equal("companyId", id), data.GreaterThan("total", 100)).SortByDescending("createdAt")
page, err := deps.Models.Invoices().Find(ctx.Context(), query.Page(2))
```

For a query of your own, declare `type Store interface` in the model's package, embedding `data.Store[Invoice]`. Implement the extra method on `InvoiceStore` in `pkgs/mongo/invoices.go`, then run `make generate`.

A migration that fails isn't recorded, so the next `db:migrate` retries it. One without `Down` can't be rolled back. `make verify` runs the project's tests against throwaway databases.

### Fields

| Type | Go type | Form input |
|---|---|---|
| `string`, or no type | `string` | text |
| `text` | `string` | text area |
| `int`, `int32`, `int64`, `float` | the same, `float64` | number |
| `decimal` | `data.Decimal` | number |
| `bool` | `bool` | checkbox |
| `time` | `time.Time` | date and time, in UTC |
| `id` | `data.ID` | text |
| `map`, `any` | `map[string]any`, `any` | JSON |
| `ref`, as in `company:ref` | `CompanyID data.ID`, indexed | select, filled from the other model |
| `[]string`, `[]ref` and so on | a slice | a list with add and remove |
| `{street,zip:string?}` | a struct | a group of fields |
| `[]{product:ref,qty:int!}` | a slice of structs | rows with add and remove |

An update changes only the fields that were sent, also inside `{...}`. Lists are replaced whole. A request can hold up to 1000 rows and list values, and JSON up to 20 levels deep.

End a field with `!` if it's required, which also refuses `0`, an empty list and an unchecked box, or with `?` if it's optional. Put fields that contain `?`, `[]` or `{}` in single quotes, or the shell changes them.

Generate the models a resource refers to first. Otherwise its form asks for an ID instead of showing a select. Past 200 records, the select becomes an input that suggests the first 200 and takes the ID of any other.

## Views

HTML views use [templ](https://templ.guide), so a mistake in a template fails the build. Choose formats with `--formats html,json,xml`; templ is only added when `html` is one of them. If you add `html` to `fibril.json` later, `fibril g resource` says how to set templ up. There is no `--views none`: use `--skip-views` on `fibril g handler` for an action without views.

## fibrillint

Projects run it as `go tool fibrillint ./...`, with no flags. It checks:

- `layout`: packages are in the right folder and only import the layers they may
- `fiberimports`: only handlers, middlewares, routers and `cmd/` import Fiber
- `handlershape`, `routershape`: resource structs and their constructors have the standard shape
- `values`: `Deps`, `Handlers`, `Middlewares`, `Routers` and resource structs hold no pointers
- `routed`: every handler has a route
- `puremodels`: models in `pkgs/models/` are plain data, with no database drivers or adapters
- `pureviews`: views don't use Fiber, implementations or `Deps`
- `viewformats`: every rendered format comes from a view function

## Not in v1

Databases other than MongoDB, and resource pages in XML.

## Developing fibril

```sh
make setup
make lint
make verify
```

`make setup` turns on the git hooks. `make lint` needs [golangci-lint](https://golangci-lint.run) v2 and runs it, then `fibrillint` and `orglint`. `EDGES` in the `Makefile` lists the folders at the repo root where outside input enters, separated by commas. `make verify` runs the unit tests and creates, changes, serves and lints real projects. The scenarios with a database need Docker, `mongod`, or `FIBRIL_TEST_MONGO_URI` with the address of a MongoDB server. Without one they are skipped, except in CI. The output goes to `evidence/`. To try local changes, run `go install ./cmd/fibril`, then `fibril new demo --fibril-source <path to this repo>`.
