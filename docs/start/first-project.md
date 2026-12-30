---
description: Create a project, add a resource and run it, with and without a database.
---

# Your first project

## Without a database

```sh
fibril new demo
cd demo
fibril g handler orders index show
fibril server
```

`http://localhost:3000` shows a welcome page with the first commands to try. It's a normal resource, so `fibril d handler home` removes it.

`http://localhost:3000/orders` answers in HTML or JSON, depending on the `Accept` header:

```sh
curl -H 'Accept: application/json' http://localhost:3000/orders
```

`fibril server` restarts the app when a file changes.

## With a database

One command adds a model and its pages:

```sh
fibril new shop --db mongo
cd shop
fibril g resource company name:string!
fibril g resource invoice title:string! total:int company:ref 'notes:text?'
fibril db:migrate
fibril server
```

`http://localhost:3000/invoices` lists, creates, edits and deletes invoices, and answers in JSON too.

The app uses the MongoDB at `MONGO_URI` in `.env`, `mongodb://127.0.0.1:27017` at first. It can be on your machine, in a container or hosted, such as Atlas. To run one in Docker, add `--compose` when you create the project, and start it before you migrate:

```sh
fibril new shop --db mongo --compose
cd shop
docker compose up -d --wait
```

## Check your work

```sh
make lint
make verify
```

`make lint` checks the code and the project's structure. `make verify` runs the tests.

Next, see [what was generated](/start/tour).
