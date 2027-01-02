<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/fibril-lockup-dark.svg">
    <img src="assets/fibril-lockup.svg" alt="fibril" width="240">
  </picture>
</h1>

A Rails-style command line for [Fiber](https://gofiber.io) v3 projects. It creates a project with a fixed structure, generates handlers, views, routes, models and migrations, and ships a linter that keeps the structure in place. It's built to work with coding agents as well as people.

The documentation is at **[gofibril.dev](https://gofibril.dev)**.

> [!WARNING]
> fibril is in beta. Commands, generated code and the packages your project imports can still change between versions. Commit before you run or upgrade it, and test before you use it in production. [Sign-in with Clerk](https://gofibril.dev/guides/clerk) has only been tested against a stand-in for Clerk, not a real account. [Files in Google Cloud Storage](https://gofibril.dev/guides/storage#google-cloud-storage) are experimental for the same reason.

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
fibril g resource company name:string!
fibril g resource invoice title:string! total:int company:ref 'notes:text?'
fibril db:migrate
fibril server
```

The app uses the MongoDB at `MONGO_URI` in `.env`, `mongodb://127.0.0.1:27017` at first. It can be on your machine, in a container or hosted, such as Atlas. To run one in Docker, add `--compose` to `fibril new` and start it with `docker compose up -d --wait`.

`http://localhost:3000/invoices` lists, creates, edits and deletes invoices, and answers in JSON too.

## Project layout

```
cmd/server/             builds Deps, then serves the app
types/                  the Deps struct and its interfaces; typestest/ builds them for tests
handlers/<resource>/    one file per action
middlewares/<name>/     same shape as handlers
routers/app.go          builds the app: error pages, notices and shared middlewares
routers/<resource>/     routes.go
views/<resource>/       view data and one file per format
views/errorpages/       the pages for errors, such as 404 and 500
pkgs/                   implementations, models and utils
AGENTS.md               instructions for coding agents; CLAUDE.md imports it
.agents/skills/fibril/  how to use fibril, for coding agents; copied to .claude/skills/fibril/
fibril.json             the project's view formats, database and public writes
fibril.lock.json        checksums that show which generated files were edited
```

With `--db mongo`, a project also has:

```
types/models.go         the Models interface, one method per model (generated)
pkgs/models/<models>/   plain structs, with no database imports
pkgs/mongo/             one store per model, with its queries and indexes
pkgs/db/migrations/     one file per migration
cmd/migrate/            runs migrations for the db: commands
views/components/       the layout, form fields, pagination and messages
middlewares/crossorigin rejects changes sent from other sites
compose.yaml            a MongoDB in Docker, only with --compose
.env                    MONGO_URI and MONGO_DB, not committed
```

[Project layout](https://gofibril.dev/concepts/layout) says which files are generated and what each layer may import.

## Learn more

- **Getting started:** [your first project](https://gofibril.dev/start/first-project) and [what was generated](https://gofibril.dev/start/tour)
- **Concepts:** [dependencies](https://gofibril.dev/concepts/dependencies), [handlers and views](https://gofibril.dev/concepts/handlers), [view formats](https://gofibril.dev/concepts/formats) and [errors](https://gofibril.dev/concepts/errors)
- **Guides:**
  - [Routes and access](https://gofibril.dev/guides/routes)
  - Databases: [models and pages](https://gofibril.dev/guides/models), [queries](https://gofibril.dev/guides/queries) and [migrations](https://gofibril.dev/guides/migrations)
  - [Emails](https://gofibril.dev/guides/emails)
  - [File storage](https://gofibril.dev/guides/storage)
  - [Sign-in](https://gofibril.dev/guides/sign-in): [passwords](https://gofibril.dev/guides/passwords), [apps](https://gofibril.dev/guides/sign-in-apps), [Clerk](https://gofibril.dev/guides/clerk) and [switching between them](https://gofibril.dev/guides/switch-sign-in)
  - [Tests](https://gofibril.dev/guides/tests)
- **Working with coding agents:** [how agents use fibril](https://gofibril.dev/guides/agents), and the docs as [an index](https://gofibril.dev/llms.txt) or [one text file](https://gofibril.dev/llms-full.txt)
- **Reference:** [commands](https://gofibril.dev/reference/commands), [field types](https://gofibril.dev/reference/fields), [`fibril.json`](https://gofibril.dev/reference/config), [environment variables](https://gofibril.dev/reference/settings) and [fibrillint rules](https://gofibril.dev/reference/fibrillint)
- **Upgrading:** [update a project](https://gofibril.dev/upgrading/) and [what isn't in v1](https://gofibril.dev/upgrading/not-in-v1)

## Developing fibril

```sh
make setup
make lint
make verify
```

`make setup` turns on the git hooks. `make lint` needs [golangci-lint](https://golangci-lint.run) v2 and runs it, then `fibrillint` and `orglint`. `make verify` runs the unit tests, creates, changes, serves and lints real projects, and builds the docs, which needs npm. The scenarios with a database need Docker, `mongod`, or `FIBRIL_TEST_MONGO_URI` with the address of a MongoDB server. Without one they are skipped. If Docker or `mongod` is there but MongoDB can't start, `make verify` stops and says why. The output goes to `evidence/`, and `evidence/.verified` names the commit it checked, so commit first. The scenario that keeps files in S3 needs Docker and Node.js. CI runs `make lint` and `go test ./...`, the tests in `pkgs/data/` with MongoDB and the ones in `pkgs/storage/` with an S3 server, but not `make verify`: run it before you push.

The documentation is in `docs/`. To read it while you change it, run `npm ci --ignore-scripts` and `npm run dev` there. Its examples come from generated projects: `verify/examples.sh` checks them, and `verify/examples.sh --update` brings them up to date. A change on `main` is published to [gofibril.dev](https://gofibril.dev) once the build and the examples pass.

To try local changes, run `go install ./cmd/fibril`, then `fibril new demo --fibril-source <path to this repo>`.
