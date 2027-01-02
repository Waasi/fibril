---
description: Every fibril command, with its aliases, flags and defaults.
---

# Commands

`g` is short for `generate`, and `d` for `destroy`. `fibril <command> --help` shows the same information in the terminal.

## Flags every command has

| Flag | What it does |
|---|---|
| `--dry-run` | Shows what would change without writing. Works with `new`, `generate`, `destroy`, `db:migrate` and `db:rollback` |
| `--force` | Overwrites existing files and skips confirmations |

With `fibril g resource`, `--force` also deletes generated files that the resource no longer needs, unless you edited them. It lists your own files that may need changes.

## fibril new

Creates a project that is ready to run.

```sh
fibril new demo
fibril new api --module github.com/acme/api --formats json
fibril new shop --db mongo
```

| Flag | Default | What it does |
|---|---|---|
| `--module` | the project's name | The Go module path |
| `--formats` | `html,json` | The [view formats](/concepts/formats): `html`, `json` and `xml` |
| `--db` | `none` | The database: `mongo` or `none` |
| `--compose` | off | With `--db mongo`, adds a `compose.yaml` that runs MongoDB in Docker |
| `--fibril-source` | the released version | Uses a local copy of fibril, for people who work on fibril itself |

## fibril generate handler

Adds a resource, or actions to one that exists. See [Routes and access](/guides/routes) for the route each action gets.

```sh
fibril g handler user list_users get_user create_user
fibril g handler user search --route "GET /users/search"
```

| Flag | Default | What it does |
|---|---|---|
| `--formats` | the project's formats | The view formats of these actions |
| `--route` | from the action's name | The route of a single action, such as `"GET /users/search"` |
| `--skip-routes` | off | Doesn't create a router |
| `--skip-tests` | off | Doesn't create tests |
| `--skip-views` | off | Doesn't create views |

## fibril generate resource

Adds a [model](/guides/models) with pages to list, show, create, edit and delete it. `fibril g scaffold` does the same.

```sh
fibril g resource company name:string!
fibril g resource invoice title:string! total:int company:ref 'notes:text?'
```

| Flag | Default | What it does |
|---|---|---|
| `--collection` | the plural, such as `invoiceItems` | The name of the collection in the database |
| `--skip-model` | off | Keeps the model that exists. Pass the fields to show on its pages |
| `--skip-tests` | off | Doesn't create tests |

## fibril generate model

Adds a model, its store and its indexes, without pages. [Field types](/reference/fields) lists what you can write after the name.

```sh
fibril g model invoice title:string! total:int company:ref 'notes:text?'
fibril g model order 'lines:[]{product:ref,qty:int!}' 'address:{street,city}?'
```

| Flag | Default | What it does |
|---|---|---|
| `--collection` | the plural, such as `invoiceItems` | The name of the collection in the database |
| `--skip-tests` | off | Doesn't create tests |

## fibril generate migration

Adds an empty [migration](/guides/migrations).

```sh
fibril g migration add_currency_to_invoices
```

## fibril generate mailer

Adds an [email](/guides/emails) and the function that sends it, or an adapter that sends emails.

```sh
fibril g mailer welcome
fibril g mailer --adapter ses
```

| Flag | Default | What it does |
|---|---|---|
| `--adapter` | none | Sets up an adapter: `console` prints emails, `ses` sends them with Amazon SES |
| `--skip-tests` | off | Doesn't create tests |

## fibril generate storage

Sets up [where the app keeps files](/guides/storage), and writes `STORAGE=disk` to `.env` and `.env.example`. Running it again changes nothing.

```sh
fibril g storage
fibril g storage --adapter s3
fibril g storage --adapter gcs
```

| Flag | Default | What it does |
|---|---|---|
| `--adapter` | `disk` | Sets up an adapter: `disk` keeps files in the folder `storage/`, for development, `s3` in Amazon S3, Cloudflare R2, Backblaze B2, MinIO or another service with the same API, `gcs` in Google Cloud Storage ([experimental](/guides/storage#google-cloud-storage)) |
| `--skip-tests` | off | Doesn't give tests a storage |

## fibril generate auth

Adds [sign-in](/guides/sign-in) with a password or with Clerk, or [switches](/guides/switch-sign-in) from one to the other.

```sh
fibril g auth --provider password
fibril g auth --provider clerk
```

| Flag | Default | What it does |
|---|---|---|
| `--provider` | required | How people sign in: `password` or `clerk` |
| `--skip-check` | off | When it switches providers, keeps the changes even if the project doesn't compile with them |

## fibril destroy handler

Removes a resource's handlers, routes and views, after asking.

```sh
fibril d handler user
```

## fibril destroy resource

Removes a model and its pages, but not its data.

```sh
fibril d resource invoice
```

## fibril destroy model

Removes a model and its store, but not its data.

```sh
fibril d model invoice
```

## fibril destroy mailer

Removes an email.

```sh
fibril d mailer welcome
```

## fibril db:migrate

Applies pending migrations and creates missing indexes.

```sh
fibril db:migrate
```

## fibril db:rollback

Undoes the last migration, or the last few.

```sh
fibril db:rollback
fibril db:rollback 2
```

## fibril db:status

Lists applied and pending migrations.

```sh
fibril db:status
```

## fibril server

Runs the app and restarts it when a file changes. `fibril s` does the same.

```sh
fibril server
```

## fibril storage:clean

Removes uploads that were never saved and are older than `STORAGE_CLEAN_AFTER`. In production, run the server program with the same argument every day, such as `./server storage:clean`: it cleans and stops.

```sh
fibril storage:clean
```

## fibril routes

Lists every route, its handler and its middlewares.

```sh
fibril routes
fibril routes --json
```

| Flag | Default | What it does |
|---|---|---|
| `--json` | off | Prints JSON |

## fibril lint

Runs the project's `make lint`: templ, golangci-lint and [fibrillint](/reference/fibrillint).

```sh
fibril lint
```

## fibril doctor

Checks that the tools fibril needs are installed, and shows how to install any that are missing. In a project with a database, it also checks that the database answers.

```sh
fibril doctor
```

## fibril version

Prints the version of fibril.

```sh
fibril version
```
