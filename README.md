<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/fibril-lockup-dark.svg">
    <img src="assets/fibril-lockup.svg" alt="fibril" width="240">
  </picture>
</h1>

A Rails-style command line for [Fiber](https://gofiber.io) v3 projects. It creates a project with a fixed structure, generates handlers, views and routes, and ships a linter that keeps the structure in place.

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

## Commands

| Command | What it does | Example |
|---|---|---|
| `new` | Creates a project | `fibril new api --module github.com/acme/api --formats json` |
| `generate handler`, `g handler` | Adds a resource, or actions to an existing one | `fibril g handler user list_users get_user` |
| `destroy handler`, `d handler` | Removes a resource, after asking | `fibril d handler user` |
| `server`, `s` | Runs the app and restarts it on changes | `fibril server` |
| `routes` | Lists every route, its handler and middlewares | `fibril routes --json` |
| `lint` | Runs the project's `make lint` | `fibril lint` |
| `doctor` | Checks the tools | `fibril doctor` |
| `version` | Prints the version | `fibril version` |

`--dry-run` shows what `new`, `generate` and `destroy` would change. `--force` overwrites existing files and skips the confirmation.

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
fibril.json             the project's view formats
fibril.lock.json        checksums that show which generated files were edited
```

The root `types.go` and `new.go` in `handlers/`, `middlewares/` and `routers/` are generated from the subfolders. Commit `fibril.json` and `fibril.lock.json`.

Projects created with v0.1.0 don't include the Fiber CLI. Run `go get -tool github.com/gofiber/cli/fiber@latest` in them, or install it globally.

## Views

HTML views use [templ](https://templ.guide), so a mistake in a template fails the build. Choose formats with `--formats html,json,xml`; templ is only added when `html` is one of them. There is no `--views none`: use `--skip-views` on `fibril g handler` for an action without views.

## fibrillint

Projects run it as `go tool fibrillint ./...`, with no flags. It checks:

- `layout`: packages are in the right folder and only import the layers they may
- `fiberimports`: only handlers, middlewares, routers and `cmd/` import Fiber
- `handlershape`, `routershape`: resource structs and their constructors have the standard shape
- `values`: `Deps`, `Handlers`, `Middlewares`, `Routers` and resource structs hold no pointers
- `routed`: every handler has a route
- `pureviews`: views don't use Fiber, implementations or `Deps`
- `viewformats`: every rendered format comes from a view function

## Not in v1

Generators for anything other than handlers, and a data layer.

## Developing fibril

```sh
make setup
make lint
make verify
```

`make setup` turns on the git hooks. `make lint` needs [golangci-lint](https://golangci-lint.run) v2 and runs it, then `fibrillint` and `orglint`. `EDGES` in the `Makefile` lists the folders at the repo root where outside input enters, separated by commas. `make verify` runs the unit tests and creates, changes, serves and lints real projects. Its output goes to `evidence/`. To try local changes, run `go install ./cmd/fibril`, then `fibril new demo --fibril-source <path to this repo>`.
