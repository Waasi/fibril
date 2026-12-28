# Features

One entry per feature. Update this file when a feature is added, changed or removed.

- **Feature**: a short name, as the heading
- **How to reach it**: what a user or caller does to trigger it
- **What it does**: the behaviour a user sees, in a sentence or two

## Create a project

- **How to reach it**: `fibril new <name>`, with `--module`, `--formats` and `--fibril-source`
- **What it does**: writes a Fiber project that passes lint and serves a welcome page at `/` and a health check at `/health`. Refuses a non-empty folder unless `--force` is passed.

## Welcome page

- **How to reach it**: `GET /` in a new project
- **What it does**: shows the app name, versions, first commands and main folders, as a page or in the project's other formats. `fibril d handler home` removes it.

## Generate a handler

- **How to reach it**: `fibril g handler <resource> <action>...`, with `--formats`, `--route`, `--skip-views` and `--skip-routes`
- **What it does**: creates the handler, views and router of a new resource. For an existing resource, adds the actions and prints the route lines to add.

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
- **What it does**: runs the project's `make lint` with its exit code, or names missing tools and their install commands

## Project linter

- **How to reach it**: `go tool fibrillint ./...` in a fibril project
- **What it does**: reports code that breaks the project structure, with how to fix it

## Runtime conventions

- **How to reach it**: import `github.com/waasi/fibril/pkgs/conventions`
- **What it does**: picks a response format from the `Accept` header, gives errors one shape, and shuts the server down after open requests finish
