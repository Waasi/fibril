# Features

One entry per feature. Update this file when a feature is added, changed or removed.

- **Feature**: a short name, as the heading
- **How to reach it**: what a user or caller does to trigger it
- **What it does**: the behaviour a user sees, in a sentence or two

## Create a project

- **How to reach it**: `fibril new <name>`, with `--module`, `--formats`, `--db`, `--compose` and `--fibril-source`
- **What it does**: writes a Fiber project that passes lint and serves a welcome page at `/` and a health check at `/health`. Refuses a non-empty folder unless `--force` is passed. `--db mongo` adds a data layer that connects to any MongoDB through `MONGO_URI`, and a health check that reports the database. `--compose` adds a file that runs MongoDB in Docker.

## Instructions for coding agents

- **How to reach it**: `fibril new`, or any `fibril g` command in an older project
- **What it does**: writes the project's rules to `AGENTS.md`, which `CLAUDE.md` imports, and the fibril skill to `.agents/skills/fibril/` with a copy in `.claude/skills/fibril/`. In an older project it adds what's missing, copies a skill you edited, and turns a `CLAUDE.md` that v0.5.0 or v0.6.0 wrote into the import. It keeps any other `CLAUDE.md` and says what to move. If the project already has an `AGENTS.md` of its own, or one of the two files links to the other, both stay as they are. Files you delete afterwards stay deleted. Every `fibril g` command says so when the two copies of the skill differ, and names the one you edited if it can tell.

## Welcome page

- **How to reach it**: `GET /` in a new project
- **What it does**: shows the app name, versions, first commands and main folders, as a page or in the project's other formats. `fibril d handler home` removes it.

## Generate a handler

- **How to reach it**: `fibril g handler <resource> <action>...`, with `--formats`, `--route`, `--skip-views`, `--skip-routes` and `--skip-tests`
- **What it does**: creates the handler, views, router and tests of a new resource. For an existing resource, adds the actions and prints the route lines to add. Every route declares its access: `conventions.Public`, or `RequireUser` once the project has sign-in, is on the `app.Use` line of the resource, and on the route itself when no declared `app.Use` covers its path. An existing action without a test gets one: full if its handler is as generated, skipped if you edited it. Tests of routes with `RequireUser` sign in with `typestest.NewSignedInDeps`, and each action gets one for signed-out visitors.

## Generate a resource

- **How to reach it**: `fibril g resource <name> <field>...` in a `--db mongo` project, with `--collection`, `--skip-model` and `--skip-tests`
- **What it does**: adds a model with pages to list, show, create, edit and delete it. Inputs follow the field types, invalid forms come back with the entered values and an error per field, and every action also answers in JSON. Its tests cover all of this without a database. With `--skip-model`, a text field that the model checks as an email is treated as one. If the model has files, its pages look after them even when they don't show them.

## Generate a model

- **How to reach it**: `fibril g model <name> <field>...` in a `--db mongo` project, with `--collection` and `--skip-tests`
- **What it does**: adds a plain struct, its MongoDB store and an index per reference, and makes it available as `deps.Models.<Models>()`. Its tests check each rule and, with a database, the store. A custom query gets a skipped test to fill in.

## Emails

- **How to reach it**: `fibril g mailer <name>`, with `--adapter console|ses` and `--skip-tests`, `fibril d mailer <name>`, and `github.com/waasi/fibril/pkgs/mail` with `mail/console`, `mail/ses` and `mail/mailtest` under it
- **What it does**: adds an email with plain text and, in projects with pages, HTML. The first one connects a `Mailer` to `Deps`, the server and the tests, or prints the lines to add if those files have another shape. It writes nothing until `Deps` can hold the `Mailer`, and leaves a mailer that you set yourself alone. `MAILER` picks the adapter; without it, emails are printed in the console and the server says so. A server with an unknown adapter or missing settings doesn't start.

## Sign-in pages

- **How to reach it**: `fibril g auth --provider password` in a `--db mongo` project with pages
- **What it does**: adds pages to sign up, sign in, sign out and reset a password, with their tests, a `User` model if there is none, the reset email and limits on how often people can try. Sign-up asks for an email and a password on one form and signs the person in. Signing in and asking for a reset link answer the same whether or not the email has an account. `PASSWORD_ALGORITHM` chooses how passwords are hashed. A project from v0.5.0 gets it when the command runs again, or shows what to add if its server file was changed. `Auth` in `Deps` says who is signed in, and `router.middlewares.Authentication.RequireUser` keeps everyone else out of a route: pages go to `/sign-in` and back, JSON gets a 401. Routes generated from then on have it, and the ones that exist don't change: the command lists the files where anyone can still change data, or where it can't tell. It adds its own public routes to `publicWrites` in `fibril.json` when it writes them, so an entry you remove stays removed. `typestest.SignInAs` signs a user in for tests. JSON endpoints accept the same cookie. The command connects the server, the migrations and the tests, or prints the lines to add if those files have another shape. A second run changes nothing. It refuses a project whose `User` has no `Email`, or that uses its folder names for something else.

## Sign-in for APIs

- **How to reach it**: `fibril g auth --provider password` in a `--db mongo` project with `json` in `fibril.json`
- **What it does**: lets apps use `/sign-up`, `/sign-in`, `/sign-out`, `/forgot-password` and `/reset-password` with JSON. They get an access token and a refresh token, never a cookie. `POST /refresh` replaces both. Wrong passwords and used refresh tokens get a 401, other problems a 422 with a message per field. The limits on how often people can try are shared with the pages. The public keys are at `/.well-known/jwks.json`, unless the key is a shared secret. The `TOKEN_` settings choose the key, the algorithm, how long tokens last and how sessions are checked, and `.env` gets a random key. In a project that adds `json` or `html` later, run the command again. It updates the sign-in files, and stops if you changed one that needs a new version. A project without `html` gets only these endpoints: no pages, cookies or redirects. Its reset email links to `FRONTEND_URL`, the address of the app or site, and has HTML only if the project has templ. Browsers can only call it from its own address. The server doesn't start with a wrong setting and names it.

## Sign-in with Clerk

- **How to reach it**: `fibril g auth --provider clerk` in a `--db mongo` project with `html` or `json`
- **What it does**: adds `/sign-up`, `/sign-in` and `/sign-out` with Clerk's components, the webhook `POST /webhooks/clerk`, a `User` model with a `ClerkID` if there is none, and tests that use an in-memory Clerk. `@clerk()` in `components.Page` loads Clerk's script on the pages that use that layout, which keeps its short-lived cookie fresh. Someone whose cookie expired passes through `/sign-in` and returns to the page they asked for. If the server refuses them again, the page says so instead of redirecting forever. The server doesn't start with a wrong `CLERK_` setting, with a publishable key of another instance, or with a test key next to a live one, and names the setting. It can't notice a secret key of another instance of the same kind. A project without `html` gets the webhook and the `User` only: apps send Clerk's session token as a bearer token, and the cookie is ignored. A project has one provider at a time: see "Switching the sign-in provider".

## Switching the sign-in provider

- **How to reach it**: `fibril g auth --provider <the other one>` in a project with sign-in, then `fibril db:migrate`. `--dry-run` shows the changes, `--force` replaces sign-in files you changed, and `--skip-check` keeps the result even if the project doesn't compile with it
- **What it does**: replaces password sign-in with Clerk, or the other way around, in projects with pages, JSON or both. It changes the sign-in files, the wiring, `publicWrites` and `.env.example`, adds new settings to `.env` without removing any, and lists every file it creates, updates and deletes. Handlers, policies and views of the project stay. It stops before writing if a sign-in file was changed, if the `User` doesn't fit or if a name is taken. After writing, it compiles the project with its tests. If that fails, for example because the project's code uses something only the old provider has, it shows the errors and puts every file back, as it does when someone stops it with Ctrl-C. A run that was killed can be repeated. Accounts stay and everyone signs in again. To Clerk, the migration lets several users have the same email, and people get their account by the email that Clerk verified. To passwords, the migration deletes the passwords and reset links of accounts that Clerk users got, because someone else may have set them. Those people use "forgot password". The mailer stays.

## Migrations

- **How to reach it**: `fibril g migration <name>`, `fibril db:migrate`, `fibril db:rollback [n]`, `fibril db:status`
- **What it does**: creates, applies, undoes and lists versioned changes to the data. A failed migration is retried on the next run. `db:migrate` also creates missing indexes.

## Destroy a resource or a model

- **How to reach it**: `fibril d resource <name>`, `fibril d model <name>`
- **What it does**: lists the files, asks, then deletes them. The data stays in the database.

## Destroy a handler

- **How to reach it**: `fibril d handler <resource>`
- **What it does**: lists the files, warns about edited ones, asks, then deletes them and updates the root files

## Development server

- **How to reach it**: `fibril server`
- **What it does**: runs the app through `fiber dev`, regenerating code and restarting on every change

## List routes

- **How to reach it**: `fibril routes`, with `--json`
- **What it does**: starts the app without listening and prints the routes it registered

## Project checks

- **How to reach it**: `fibril lint`, `fibril doctor`
- **What it does**: runs the project's `make lint` with its exit code, or names missing tools and their install commands. With a database, `doctor` also checks that the MongoDB at `MONGO_URI` answers. If it doesn't, it names the address without credentials and says how to set it.

## Project linter

- **How to reach it**: `go tool fibrillint ./...` in a fibril project
- **What it does**: reports code that breaks the project structure, with how to fix it. Every route in `routers/` and `cmd/` must say who may use it, on itself or on an `app.Use` or group above it. In a project with sign-in, a public route that changes data must be listed in `publicWrites` in `fibril.json`, and entries that no public route uses are reported. Such routes in `cmd/` are always reported: they belong in `routers/`.

## Test helpers

- **How to reach it**: import `conventions/conventionstest` and `data/datatest` from `github.com/waasi/fibril/pkgs`, and the project's own `types/typestest`
- **What it does**: sends requests to the whole app and checks the answers, with an in-memory store per model in place of the database. `WithBearer` sends an API token, and `datatest` keeps sessions, passwords and reset tokens in memory. Each request waits for the background tasks it started.

## Error pages

- **How to reach it**: return an error from a handler, or open an address that doesn't exist
- **What it does**: answers with a page from `views/errorpages/`, or JSON or XML, and the matching status. Unexpected errors and panics are logged and never shown. A format added to `fibril.json` later gets its pages with the next `fibril g handler` or `fibril g resource`.

## Upgrade check

- **How to reach it**: `fibril g handler`, `g resource`, `g model`, `g mailer`, `g storage` or `g auth` in a project with an older fibril
- **What it does**: refuses when the new code needs a newer library and prints the command that updates it. New routes need v0.5.0, for `conventions.Public`; password sign-in needs v0.6.0, for `Settings.Algorithm`; `fibril g storage` needs v0.8.0; models need v0.4.0. Adds the shared files an older project is missing, instructions for coding agents included.

## Runtime conventions

- **How to reach it**: import `github.com/waasi/fibril/pkgs/conventions`
- **What it does**: picks a response format from the `Accept` header, remembers it for the route, gives errors one shape, redirects with a one-time notice that the layout shows, rejects changes sent from other sites, and shuts the server down after open requests and background tasks finish. `InBackground` runs a task after the answer is sent. `LimitRequests` refuses too many requests with the same key with a 429, counted separately by each server process. `Proxies.ClientNetwork` tells clients apart by address, and believes `X-Forwarded-For` only from the proxies it's given. `ReturnPath` reads `return_to` and accepts only addresses on this site. `FormValue` reads one value from a form or a JSON body, or from the query of a `GET`, and `CheckBody` refuses other bodies.

## Authentication core

- **How to reach it**: `Authenticate`, `RequireUser`, `Public`, `CurrentUser` and `CurrentSession` in `pkgs/conventions`, the types in `pkgs/models/auth`, and `mongo.NewSessions`. `pkgs/password` is the first sign-in provider, and `fibril g auth` connects it: see "Sign-in pages".
- **What it does**: finds out who sends each request and keeps signed-out visitors away. `Public` marks a route as open to everyone and changes nothing else. Pages go to sign-in with the requested address in `return_to`, which the sign-in page must check before using. APIs get a 401. An `Authenticator` returns `models.ErrNotFound` for nobody, and any other error becomes a logged 500. MongoDB stores only a digest of each session ID and removes ended sessions. `Extend` prolongs a session. API sessions also get a refresh token, stored as a digest. A replaced session also keeps its replacement's token, encrypted with the used one, for as long as ended sessions are kept, so whoever has both the database and a used token can read the current one. `Rotate` takes that token once and replaces the session with a new one of the same family. A repeat within `Settings.GraceWindow`, 10 seconds by default, returns the same replacement. A later repeat ends the family and returns `ErrReusedToken`. `InvalidateUser` followed by `Create` signs a user out everywhere else.

## Password sign-in

- **How to reach it**: `password.New` in `pkgs/password`, with `accounts.New` from `pkgs/data/accounts`, `mongo.NewPasswords`, `mongo.NewResetTokens` and `mongo.NewSessions`. Handlers use it as `auth.PasswordSignIn` and send the cookie with `conventions.SetSessionCookie`. `mongo.NewResetTokens` and `mongo.NewSessions` each need `CreateIndexes`, and the user model needs a unique index on `email`. `mongo.EndLinkedSignIns` removes the passwords and reset tokens of users who are linked to another provider, and signs everyone out. Deleting a document of a model with a `SignInEmail` method, such as `User`, through its MongoDB store also deletes its password, reset tokens and sessions, but no documents of the project's own in collections with those names.
- **What it does**: signs people up, in and out with an email and a password, and resets or changes the password. Passwords are stored as hashes, apart from the user: argon2id by default, or bcrypt or PBKDF2 with `Settings.Algorithm`. Every hash is read by what it says about itself, so passwords keep working after a change, and signing in replaces an outdated hash. bcrypt reads 72 bytes, so it refuses longer new passwords, and longer existing ones keep their hash. Wrong passwords and unknown emails get the same answer, after the same work unless the account still has an outdated hash. Sign-up does say when an email is taken. Sessions last 30 days from the last visit. A reset link works once, for 30 minutes, while the account keeps that email, and ends every session. Changing the password or email needs the current password and ends every other session. `ChangeEmail` doesn't check that the new address belongs to the person. The app's address must start with `https://`, except on localhost, and decides whether the cookie is `Secure`.

## Password sign-in for APIs

- **How to reach it**: `password.NewTokens` in `pkgs/password`, with a `password.Provider`, the keys of `tokens.New` from `pkgs/password/tokens`, and how to check sessions. Handlers use it as `auth.TokenSignIn`. `fibril g auth` connects it in projects with JSON: see "Sign-in for APIs".
- **What it does**: signs people in with an access token and a refresh token instead of a cookie. Access tokens are JWTs that last 15 minutes, signed with `hs256`, `eddsa` or `rs256`, and name their key in `kid`. Tokens of the previous key are still accepted, so keys can be replaced, and `PublicKeys` returns the public ones as a JWKS. With `CheckAlways`, a token stops working as soon as its session ends or is refreshed. With `CheckOnRefresh`, it works until it expires, without reading the session. Session cookies still work, but a wrong token never falls back to one. Signing out ends every session of that sign-in. Wrong settings are a `tokens.InvalidSetting` that names the setting.

## Clerk sign-in

- **How to reach it**: `clerk.New` in `pkgs/clerk`, with `accounts.NewClerk` from `pkgs/data/accounts`. It's an `auth.Authenticator`, and a handler passes webhooks to `Receive`. The user model needs a unique index on `clerkId`. `fibril g auth` connects it: see "Sign-in with Clerk". `Page` returns the settings for the pages, and `clerkpage` hands them over. Tests use `clerktest`, which needs no network.
- **What it does**: signs in people who have a Clerk session token in `Authorization: Bearer`, or in Clerk's `__session` cookie with `ReadsCookie`, which needs a `PublishableKey`. It checks the signature, the issuer and the page the token was made for, which must be in `AuthorizedParties`. Tokens that name no page are refused unless `AcceptsMissingParty` is set. Clerk's `sid` is the session's `FamilyID`. Clerk's keys are kept in memory and read again only when a token names a new one. If Clerk can't be reached, the request fails instead of signing people out. A user is created on their first request or by the `user.created` webhook, whichever comes first, and `user.updated` and `user.deleted` keep them current. Webhooks must be signed and at most 5 minutes old. For new and changed users, the user is read from Clerk again, so late or repeated webhooks do no harm. If saving or removing a user fails, the webhook fails too, and Clerk sends it again. Only a verified primary email is stored, in lower case. If exactly one user has that email and no Clerk ID, such as an account from password sign-in, the person gets that account on their first sign-in, whoever created it. An email verified later doesn't link an account, and the server logs that. Wrong settings are a `clerk.InvalidSetting` that names the setting, such as a publishable key of another instance than the issuer, or a test key next to a live one.

## Data library

- **How to reach it**: import `github.com/waasi/fibril/pkgs/data`, and `data/mongo`, `data/migrate` or `data/forms` under it
- **What it does**: gives every model one `Store` interface with a query builder, pages, validation messages and timestamps, whatever the database. `forms` reads, saves and refills HTML forms. A repeated ID or a repeated value in a unique index is a `data.ErrDuplicate`. Unique indexes ignore missing and empty values, so many records can have none.

## File storage

- **How to reach it**: the field types `image`, `audio`, `video` and `file` in `fibril g resource` and `fibril g model`, such as `'cover:image?'` or `'clips:[]video'`. `fibril g storage`, with `--adapter disk|s3|gcs` and `--skip-tests`, `fibril storage:clean`, and `github.com/waasi/fibril/pkgs/storage`, with `storage/files`, `storage/files/filestest`, `storage/disk`, `storage/s3`, `storage/gcs` and `storage/memory` under it, and `conventions.ServeFiles`. Model fields have the type `data.File` and a `file` tag.
- **What it does**: a resource with files gets a route that gives upload links, such as `POST /episodes/uploads`, with the access of its other routes, a form that uploads straight to the storage with progress and retries, images and players on its pages, and tests. The first field with a file also sets up the storage and, in projects with pages, adds `views/components/files.templ`. `fibril g storage` connects a `Storage` to `Deps`, the server, the routers and the tests, or prints the lines to add if those files have another shape. `STORAGE` picks the adapter, and the server doesn't start without it. `s3` keeps files in Amazon S3 or a service with the same API, `gcs` in Google Cloud Storage, which is experimental until it has been tried with a real bucket, and both can keep public files in a bucket of their own. `fibril storage:clean` removes uploads that were never saved, and so does the server program with the argument `storage:clean`. `files.New` reads the limits in a model's `file` tags. `Link` gives an upload link for a field, after checking the size and type. `Create`, `Update` and `Delete` save a record together with its files: they check each upload's size and real type, keep it under a new random key, and delete replaced files once the record is saved. `Show` adds links to view the files, which expire, except for public fields. `filestest` uploads samples in tests. `forms` reads only the key and name of a file, and keeps the details of files that didn't change.

## Documentation site

- **How to reach it**: https://gofibril.dev, from the pages in `docs/`
- **What it does**: explains fibril, with search, a sidebar, and light and dark mode. `/llms.txt` lists every page with a summary and `/llms-full.txt` has all of them as Markdown. The code it shows comes from generated projects or is run in one, the reference pages are compared with the commands, flags, field types, settings and lint rules in the code, the README's links to the site and to files are checked, and a change on `main` is only published if those checks pass
