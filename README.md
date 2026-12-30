<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/fibril-lockup-dark.svg">
    <img src="assets/fibril-lockup.svg" alt="fibril" width="240">
  </picture>
</h1>

A Rails-style command line for [Fiber](https://gofiber.io) v3 projects. It creates a project with a fixed structure, generates handlers, views, routes, models and migrations, and ships a linter that keeps the structure in place. It's built to work with coding agents as well as people.

> [!WARNING]
> fibril is in beta. Commands, generated code and the packages your project imports can still change between versions. Commit before you run or upgrade it, and test before you use it in production. [Sign-in with Clerk](#sign-in-with-clerk) has only been tested against a stand-in for Clerk, not a real account.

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

## Commands

| Command | What it does | Example |
|---|---|---|
| `new` | Creates a project | `fibril new api --module github.com/acme/api --formats json` |
| `generate handler`, `g handler` | Adds a resource, or actions to an existing one | `fibril g handler user list_users get_user` |
| `generate resource`, `g resource` | Adds a model with pages to list, show, create, edit and delete it | `fibril g resource invoice title:string! company:ref` |
| `generate model`, `g model` | Adds a model, its store and its indexes | `fibril g model invoice title:string! total:int` |
| `generate migration`, `g migration` | Adds a migration | `fibril g migration add_currency` |
| `generate mailer`, `g mailer` | Adds an email and the function that sends it, or an adapter that sends emails | `fibril g mailer welcome` |
| `generate auth`, `g auth` | Adds sign-in with a password, with pages, tokens for apps or both, or with [Clerk](https://clerk.com) | `fibril g auth --provider password` |
| `db:migrate` | Applies pending migrations and creates missing indexes | `fibril db:migrate` |
| `db:rollback` | Undoes the last migration, or the last few | `fibril db:rollback 2` |
| `db:status` | Lists applied and pending migrations | `fibril db:status` |
| `destroy handler`, `d handler` | Removes a resource, after asking | `fibril d handler user` |
| `destroy resource`, `destroy model` | Removes one, but not its data | `fibril d resource invoice` |
| `destroy mailer`, `d mailer` | Removes an email | `fibril d mailer welcome` |
| `server`, `s` | Runs the app and restarts it on changes | `fibril server` |
| `routes` | Lists every route, its handler and middlewares | `fibril routes --json` |
| `lint` | Runs the project's `make lint` | `fibril lint` |
| `doctor` | Checks the tools | `fibril doctor` |
| `version` | Prints the version | `fibril version` |

`--dry-run` shows what `new`, `generate`, `destroy`, `db:migrate` and `db:rollback` would change. `--force` overwrites existing files and skips the confirmation. With `g resource` it also deletes generated files the resource no longer needs, unless you edited them, and lists your own files that may need changes.

### Tests

`g handler`, `g resource` and `g model` also write tests, which you can change. Pass `--skip-tests` to leave them out.

- Handler tests send requests to the whole app and check the status of every format. For a resource, they also check its pages, forms, errors and notices. They use in-memory stores, so they need no database.
- Model tests check that valid records pass and that every rule reports its field.
- Store tests in `pkgs/mongo/` need a database and are skipped without one. A query of your own gets a skipped test to fill in.

`make verify` runs them all. Three packages help you write more:

```go
deps := typestest.NewDeps()
app := conventionstest.New(t, routers.NewApp(deps))
saved := datatest.Seed(t, deps.Models.Invoices(), invoicestest.New())[0]
app.Get("/invoices/"+saved.ID.String(), conventionstest.HTML).Expect(200).Shows(saved.Title)
app.SubmitForm("/invoices", url.Values{"title": {""}}).Expect(422).Shows("Title is required")
```

- `pkgs/conventions/conventionstest` sends requests as a browser on the same site would, and reads the answers
- `pkgs/data/datatest` has the in-memory store, which passes the same tests as the MongoDB one
- your project's `types/typestest` builds the dependencies

### Emails

`fibril g mailer welcome` adds `views/mailers/welcome.go`, with the email's data and plain text, and `welcome.templ`, with its HTML. Projects without HTML pages send plain text only. The first one also adds a `Mailer` to `Deps`, so any handler can send it:

```go
err := mailers.SendWelcome(ctx.Context(), deps.Mailer, user.Email, mailers.Welcome{Name: user.Name, Link: link})
```

Emails are printed in the console until you choose an adapter. `fibril g mailer --adapter ses` adds Amazon SES, which `MAILER=ses`, `MAIL_FROM` and `AWS_REGION` turn on. For another service, add a case to `newMailer` in `cmd/server/mailer.go`. In tests, `mailtest.New()` keeps the emails it's given, and `typestest.NewDeps()` already uses it.

A project created before v0.5.0 needs a newer fibril first. The command says so and changes nothing.

### Sign-in

`fibril g auth --provider password` adds `/sign-up`, `/sign-in`, `/sign-out`, `/forgot-password` and `/reset-password` to a `--db mongo` project: pages if `fibril.json` lists `html`, endpoints for apps if it lists `json`. It uses your `User` model if it has an `Email`, and generates one otherwise. Run `fibril db:migrate` afterwards to create its indexes.

From then on, `fibril g resource` and `fibril g handler` keep signed-out visitors away from the routes they add. Routes you already had don't change: the command lists the files where anyone can still change data, unless `publicWrites` has those routes. It also lists a file when it can't tell. To protect one, ask for a user in its `routes.go`, before the handler or on the `app.Use` line above it:

```go
app.Get("/invoices", router.middlewares.Authentication.RequireUser, router.handlers.Invoice.ListInvoices)
```

To open a new route to everyone, replace `RequireUser` with `conventions.Public`, and remove its `Unauthenticated` test. If it changes data, add it to `publicWrites` in `fibril.json` too: see [Routes](#routes).

Signed-out visitors are sent to `/sign-in` and come back afterwards. JSON requests get a 401. In a handler, `conventions.CurrentUser[users.User](ctx)` returns the signed-in user, and `false` if there is none. In tests, `typestest.NewSignedInDeps()` signs every request in, and `typestest.SignInAs(deps, user)` does it as a user you saved. `typestest.NewDeps()` signs nobody in.

| Setting | What it is |
|---|---|
| `APP_URL` | The address of the app, for links in emails. It must start with `https://`, except on localhost. Without pages, it's the address of the API, which its tokens name as their issuer. |
| `PASSWORD_ALGORITHM` | How passwords are hashed: `argon2id`, `bcrypt` or `pbkdf2-sha256`. See [Passwords](#passwords) |
| `FRONTEND_URL` | Only without pages: the address of your app or site, for the link that resets a password. It must start with `https://`, except on localhost. |
| `TRUSTED_PROXIES` | The addresses of the proxies in front of the app, such as `10.0.0.0/8`, separated by commas. Without them, everyone behind a proxy shares the same limits. |

Change the limits in `middlewares/ratelimit/new.go`. They are kept in memory, so each server counts its own requests.

#### Passwords

Passwords aren't on the user. Their hashes are in a collection of their own, `passwords`, where each one has the `_id` of its user. That way, a page, a JSON answer or a log line that shows a user can't leak a hash. To look one up in `mongosh`:

```js
db.passwords.findOne({ _id: db.users.findOne({ email: "ada@example.com" })._id })
```

Deleting a user through `deps.Models.Users()` also deletes their password, their links to reset it and their sessions. Deleting the document directly in the database doesn't.

`PASSWORD_ALGORITHM` chooses how passwords are hashed:

| Value | When to use it |
|---|---|
| `argon2id` | The default |
| `bcrypt` | To share passwords with another system that uses it. It only reads 72 bytes, so longer new passwords are refused |
| `pbkdf2-sha256` | If a rule you have to follow asks for PBKDF2 |

You can change it at any time. Passwords keep working, because each hash says how it was made. People move to the new algorithm the next time they sign in, except with a password that bcrypt can't read whole: it keeps its old hash. Until everyone has moved, sign-in can take a different time for people with an old hash, which hints that an email has an account.

If you run several servers, update fibril on all of them before you change the setting. A server with v0.5.0 can't read the new hashes, so going back to that version locks people out until they reset their password.

To bring people over from another system, save their bcrypt hashes, which start with `$2a$`, `$2b$` or `$2y$`, after you create the users:

```go
err := mongo.NewPasswords(database).Save(ctx, user.ID, hash)
```

To change the cost, set `Cost` in `password.Settings` in `cmd/server/authentication.go`. For `bcrypt` and `pbkdf2-sha256`, it only has `Passes`: bcrypt's cost, 12 by default, or the number of iterations, 600,000 by default. A cost only fits its own algorithm.

#### Sign-in for apps

If `fibril.json` lists `json`, apps can sign in too. The same addresses answer `Accept: application/json` with tokens instead of a cookie:

```sh
curl -X POST localhost:3000/sign-in -H 'Accept: application/json' -H 'Content-Type: application/json' \
  -d '{"email":"ada@example.com","password":"correct horse battery"}'
```

Send the `accessToken` as `Authorization: Bearer <token>`. It lasts 15 minutes. `POST /refresh` with `{"refreshToken":"..."}` returns a new pair and ends the old one. Using an old refresh token again after a few seconds signs out everyone who had it. `POST /sign-out` with either token ends both.

A project with only `json` gets no pages, page templates or cookies. Signed-out requests get a 401, never a redirect. The email that resets a password links to `/reset-password` at `FRONTEND_URL`, the address of your app or site. That page sends the link's `token` and the new `password` to `POST /reset-password`.

Mobile apps, other servers and sites at the API's own address can call it. Browsers can't call it from a site at another address: put both behind the same address with a proxy.

If you add `html` or `json` to `fibril.json` later, run the command again. It adds the missing part, and stops if you changed a file that needs a new version.

The settings are in `.env`:

| Setting | What it is |
|---|---|
| `TOKEN_KEY` | Signs the tokens. `.env` gets a random one. Use another in production: `openssl rand -base64 32` |
| `TOKEN_ALGORITHM` | `hs256`, or `eddsa` or `rs256` with a private key in PEM format, whose public key is then at `/.well-known/jwks.json` |
| `TOKEN_KEY_ID` | Names the key. By default, a name derived from the key |
| `TOKEN_PREVIOUS_KEY`, `TOKEN_PREVIOUS_KEY_ID` | The key you replaced. Its tokens are accepted while it's set |
| `TOKEN_LIFETIME` | How long an access token lasts, such as `15m` |
| `TOKEN_GRACE` | How long a used refresh token still returns the same answer, for requests sent twice, such as `10s` |
| `TOKEN_SESSION_CHECK` | `always` ends access tokens as soon as their session ends. `refresh` lets them expire, and reads the database less |

#### Sign-in with Clerk

`fibril g auth --provider clerk` uses Clerk's sign-in and sign-up forms instead. It adds `/sign-up`, `/sign-in` and `/sign-out`, and keeps a local `User` for each Clerk user. A project with only `json` gets no pages and ignores Clerk's cookie: apps sign in with Clerk's own libraries. It needs no `CLERK_PUBLISHABLE_KEY`. `RequireUser` and `CurrentUser` work the same way, and apps send Clerk's session token as `Authorization: Bearer <token>`. A project uses one provider at a time, and can [switch](#switching-providers).

Copy the settings from [Clerk's dashboard](https://dashboard.clerk.com) to `.env`:

| Setting | What it is |
|---|---|
| `CLERK_ISSUER` | The Frontend API URL, such as `https://your-app.clerk.accounts.dev` |
| `CLERK_SECRET_KEY`, `CLERK_PUBLISHABLE_KEY` | The API keys. Both must belong to the same Clerk instance. The server notices if one is for testing and the other for production, but not a secret key of another instance of the same kind |
| `CLERK_WEBHOOK_SECRET` | The signing secret of the webhook. Without it, webhooks are refused |
| `CLERK_AUTHORIZED_PARTIES` | The addresses of the pages where people sign in, separated by commas. Tokens made for other pages are refused |
| `CLERK_ACCEPT_MISSING_PARTY` | `true` also accepts tokens that name no page. Only set it if your apps need it |

In the dashboard, add a webhook to `/webhooks/clerk` for `user.created`, `user.updated` and `user.deleted`. Users are also created on their first request, but only the webhook updates and deletes them. `User.Email` is their primary email, and stays empty until they verify it.

Clerk's cookie lasts about a minute, and Clerk's script renews it while a page that uses `components.Page` is open. Someone who comes back later, or from another page, passes through `/sign-in` and returns by themselves. A form sent after the cookie expired isn't saved, and has to be filled in again.

In tests, `clerktest.New()` replaces Clerk, so they need no account or network.

#### Switching providers

To move a project from passwords to Clerk, or back, run the command with the other provider. Commit first, and look at what would change:

```sh
fibril g auth --provider clerk --dry-run
fibril g auth --provider clerk
fibril db:migrate
```

Your handlers, policies and views stay as they are, because `RequireUser` and `CurrentUser` work the same way with both. The command replaces the sign-in files, the wiring and the settings, and lists what it did. It adds a migration, so run `fibril db:migrate` before you start the server.

The command stops before it writes anything if:

- you changed a sign-in file that has to be replaced or deleted. `--force` does it anyway
- your `User` doesn't fit the new provider: it says what to change
- one of your files has a name that the new provider needs

Then it compiles the project. If your code still uses something that only the old provider has, such as `Auth.Passwords`, it shows the compiler's errors and puts every file back as it was. To keep the new files and fix your code afterwards, pass `--skip-check`.

If you stop it with Ctrl-C, it puts the files back too. If it's killed halfway, run it again and check your code with `go vet ./...`.

Everyone has to sign in again. Accounts stay:

| | What happens to people |
|---|---|
| To Clerk | On their first sign-in, people get the account that has the email Clerk verified. Password sign-up doesn't check emails, so an account made with someone else's address goes to the owner of that address. Someone who verifies their email only later starts with a new account, and the server logs it |
| To passwords | People who used Clerk set a password with "forgot password", which needs an email on their account. A password they had before Clerk doesn't work anymore, since someone else may have set it. People who never used Clerk keep theirs |

Settings are removed from `.env.example` if nothing reads them anymore. `.env` only gets new ones, so you can switch back without losing a key.

### Working with coding agents

Any coding agent that can run commands can use fibril the way you do:

- **It generates code instead of writing it by hand.** `fibril g` adds handlers, resources, models, migrations, emails and sign-in, and `--dry-run` shows what a command would change.
- **Every project comes with instructions for it.** `AGENTS.md` describes the project's structure and rules. `CLAUDE.md` only imports it, for Claude Code. A fibril skill explains the commands. It's in `.agents/skills/fibril/`, where Codex, Gemini CLI and OpenCode look, with a copy in `.claude/skills/fibril/` for Claude Code.
- **It can correct itself.** `fibrillint` checks the structure, and its messages say how to fix the problem. `make lint` also fails when an action has no test.

These checks only run when someone runs `make lint`. Generated projects have no git hooks and no CI, so add them if you want every commit checked.

If you change the skill, change both copies. The next `fibril g` command says so if they differ.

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

Every generated route says who may use it. `conventions.Public` means everyone. In `routes.go`, it's on the `app.Use` line that covers the resource, or on the route itself if no such line does. In a project with [sign-in](#sign-in), new routes have `router.middlewares.Authentication.RequireUser` instead, for signed-in people.

`make lint` reports a route that says neither. Once a project has sign-in, it also reports public routes that change data, unless `publicWrites` in `fibril.json` lists them. `fibril g auth` lists its own routes, and you add yours:

```json
{
  "formats": ["html", "json"],
  "db": "mongo",
  "publicWrites": ["POST /sign-in", "POST /webhooks/stripe"]
}
```

Each entry is a method and the path as `routes.go` declares it, such as `PUT /shared/:id`. `make lint` also reports entries that no public route uses.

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

The root `types.go` and `new.go` in `handlers/`, `middlewares/` and `routers/` are generated from the subfolders. Commit `fibril.json` and `fibril.lock.json`.

A handler returns its errors. The app logs unexpected ones and answers with a page from `views/errorpages/`, or the same in JSON: 404 for a missing record, 406 for a format the route doesn't have, 400 for a request it can't read and 500 for the rest, panics included.

### Upgrade an older project

Existing code keeps working. Projects older than v0.5.0 have to update fibril before `fibril g handler` and `fibril g resource`, because new routes use `conventions.Public`, and projects older than v0.6.0 before `fibril g auth --provider password`:

```sh
go get github.com/waasi/fibril@latest && go mod tidy
```

Projects with password sign-in from v0.5.0 get the `PASSWORD_ALGORITHM` setting when you run `fibril g auth --provider password` again. If you changed `cmd/server/authentication.go`, the command shows what to add instead. Deleting a user removes their password as soon as you update fibril. If a model of your own has a method called `SignInEmail`, deleting one of its documents also removes the sign-in data with the same ID.

Projects from v0.6.0 or earlier get `AGENTS.md` and `.agents/skills/fibril/` with the next `fibril g` command. If `CLAUDE.md` is still as v0.5.0 or v0.6.0 wrote it, it becomes the line `@AGENTS.md`. Otherwise it stays as it is, and the command says what to move. If you already have an `AGENTS.md`, both files stay as they are: copy fibril's rules from `CLAUDE.md` into it yourself if they aren't there. See [Working with coding agents](#working-with-coding-agents).

Projects from v0.3.0 or earlier have two more steps:

1. The next `fibril g handler` or `fibril g resource` adds `routers/app.go`, `types/typestest/` and `views/errorpages/`. In `cmd/server/main.go`, use `app := routers.NewApp(deps)` in place of `fiber.New` and the lines that register routes. Until then, new pages don't show their notices.
2. `make lint` now reports actions without a test. Run the `fibril g handler` command it prints: handlers you haven't edited get a full test, and the others a skipped one to fill in.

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
compose.yaml            a MongoDB in Docker, only with --compose
.env                    MONGO_URI and MONGO_DB, not committed
```

Handlers use `deps.Models`, never the driver:

```go
query := data.Where(data.Equal("companyId", id), data.GreaterThan("total", 100)).SortByDescending("createdAt")
page, err := deps.Models.Invoices().Find(ctx.Context(), query.Page(2))
```

For a query of your own, declare `type Store interface` in the model's package, embedding `data.Store[Invoice]`. Implement the extra method on `InvoiceStore` in `pkgs/mongo/invoices.go`, then run `make generate`.

A migration that fails isn't recorded, so the next `db:migrate` retries it. One without `Down` can't be rolled back. `make verify` runs the project's tests, those of the stores against throwaway databases.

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

HTML views use [templ](https://templ.guide), so a mistake in a template fails the build. Choose formats with `--formats html,json,xml`; templ is only added when `html` is one of them. If you add `html` to `fibril.json` later, `fibril g resource` says how to set templ up, then adds the HTML error pages too. There is no `--views none`: use `--skip-views` on `fibril g handler` for an action without views.

## fibrillint

Projects run it as `go tool fibrillint ./...`, with no flags. It checks:

- `layout`: packages are in the right folder and only import the layers they may
- `fiberimports`: only handlers, middlewares, routers and `cmd/` import Fiber
- `handlershape`, `routershape`: resource structs and their constructors have the standard shape
- `values`: `Deps`, `Handlers`, `Middlewares`, `Routers` and resource structs hold no pointers
- `routed`: every handler has a route
- `access`: every route says who may use it, and public routes that change data are listed in `fibril.json`
- `tested`: every action of a handler has a test with its name, such as `TestGetUser`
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

`make setup` turns on the git hooks. `make lint` needs [golangci-lint](https://golangci-lint.run) v2 and runs it, then `fibrillint` and `orglint`. `make verify` runs the unit tests, creates, changes, serves and lints real projects, and builds the docs, which needs npm. The scenarios with a database need Docker, `mongod`, or `FIBRIL_TEST_MONGO_URI` with the address of a MongoDB server. Without one they are skipped. If Docker or `mongod` is there but MongoDB can't start, `make verify` stops and says why. The output goes to `evidence/`, and `evidence/.verified` names the commit it checked, so commit first. CI runs `make lint` and `go test ./...`, and the tests in `pkgs/data/` with MongoDB, but not `make verify`: run it before you push.

The documentation is in `docs/`. To read it while you change it, run `npm ci --ignore-scripts` and `npm run dev` there. Its examples come from generated projects: `verify/examples.sh` checks them, and `verify/examples.sh --update` brings them up to date. A change on `main` is published to [gofibril.dev](https://gofibril.dev) once the build and the examples pass.

To try local changes, run `go install ./cmd/fibril`, then `fibril new demo --fibril-source <path to this repo>`.
