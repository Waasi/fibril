# Working in this repo

- For every coding task, load the `wastack:sdlc` skill first and follow it.
- Restate the task in your own words before changing code.
- Run `make lint` after changes and fix every error.
- Commit, then run `make verify` before saying work is done, and summarize the `evidence/` output in the PR description.
- Ask before making a hard-to-undo decision, such as storage, a new dependency or a public interface. Approved ones are in [docs/decisions/](docs/decisions/).
- Comments are not allowed (enforced by lint). Express intent in names and tests.
- When corrected, propose a lint rule, type or test that would have caught it.
- Feature map: [FEATURES.md](FEATURES.md)

## Layout

- `cmd/fibril/`: the CLI. One file per command; the only place that combines packages from `pkgs/`.
- `cmd/fibrillint/`: the linter that projects run
- `cmd/fibrilroots/`: regenerates a project's root files, called by `go generate`
- `pkgs/models/`: names, actions, routes and formats, with their naming rules. `auth` has the session and sign-in types that generated projects import.
- `pkgs/generator/`: `engine` renders and writes files, `scaffold` holds the templates, `resource` adds and removes resources, `roots` builds the root files, `schema` parses model fields, `lockfile` tracks edits, `project` finds and reads a project, `wiring` adds dependencies, middlewares and migration steps to a project's existing files
- `pkgs/data/`: the runtime data layer that generated projects import. `mongo` is its MongoDB adapter, `migrate` runs migrations, `forms` reads, saves and refills forms, `datatest` is the in-memory store for tests and `storetest` the tests every store must pass. Both also cover sessions, passwords and reset tokens. `accounts` finds and creates the users that sign in.
- `pkgs/mail/`: the `Mailer` that generated projects import. `console` prints emails, `ses` sends them with AWS and `mailtest` keeps them for tests.
- `pkgs/storage/`: the `Storage` that generated projects import, its settings and links. `files` checks, saves and deletes the files of a record, and `filestest` uploads samples in tests. `disk` keeps files in a folder, `s3` and `gcs` in a bucket, `memory` in memory for tests, and `storagetest` has the tests every storage must pass.
- `pkgs/password/`: signs people in with an email and a password, for generated projects. `tokens` signs and checks access tokens.
- `pkgs/clerk/`: signs people in with Clerk, for generated projects. `clerkpage` hands its settings to the pages and `clerktest` is an in-memory Clerk for tests.
- `pkgs/analyzers/`: one folder per lint rule, tested together in `analyzers_test.go`
- `pkgs/conventions/`: the runtime package that generated projects import. `conventionstest` sends requests in tests and `notices` hands the one-time notice to the layout.
- `pkgs/utils/inflect/`: naming rules, such as plurals and labels
- `pkgs/utils/testfiles/`: lists the tests a folder has
- `pkgs/toolchain/`: runs external commands and backs `fibril doctor`
- `verify/`: the end-to-end test. `examples.sh` checks the code that the docs show. `clerk_page.mjs` and `upload_form.mjs` check the scripts of Clerk's pages and of upload forms with Node.js, `upload_examples.mjs` runs the examples of the storage guide, and `upload.mjs` uploads a file like an app would.
- `tools/`: a separate `go.mod` for lint tools only this repo uses, so generated projects don't inherit them
- `assets/`: the logo files the README shows
- `docs/`: the documentation site, built with VitePress. `.vitepress/` has its settings, theme and checks, and `snippets/` the code that pages show. Don't edit `snippets/{demo,shop,members,media}` or a `message.txt`: `verify/examples.sh --update` writes them.
- `docs/decisions/`: one record per approved decision

Templates end in `.tmpl` and use `[%` and `%]` as delimiters.
