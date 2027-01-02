---
description: fibril is a Rails-style command line for Fiber v3 projects, built to work with coding agents as well as people.
---

# fibril

fibril is a Rails-style command line for [Fiber](https://gofiber.io) v3 projects. It creates a project with a fixed structure, generates handlers, views, routes, models and migrations, and ships a linter that keeps the structure in place. It's built to work with coding agents as well as people.

```sh
go install github.com/waasi/fibril/cmd/fibril@latest
fibril new shop --db mongo
```

> [!WARNING]
> fibril is in beta. Commands, generated code and the packages your project imports can still change between versions. Commit before you run or upgrade it, and test before you use it in production. [Sign-in with Clerk](/guides/clerk) has only been tested against a stand-in for Clerk, not a real account. [Files in Google Cloud Storage](/guides/storage#google-cloud-storage) are experimental for the same reason.

## Where to start

- [Install fibril](/start/install) and [create your first project](/start/first-project)
- [Learn how a project is laid out](/concepts/layout)
- [Add sign-in](/guides/sign-in), [emails](/guides/emails) or [your own queries](/guides/queries)
- [Look up a command](/reference/commands) or a [field type](/reference/fields)
- [Upgrade a project](/upgrading/)
- [Use it with a coding agent](/guides/agents). For agents, this site is also [an index](https://gofibril.dev/llms.txt) and [one text file](https://gofibril.dev/llms-full.txt)

These pages describe the `main` branch, which can be ahead of the last release.
