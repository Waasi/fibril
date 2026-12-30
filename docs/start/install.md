---
description: Install the fibril command and check the other tools it needs.
---

# Install

You need [Go](https://go.dev/dl/). Install fibril and check the rest:

```sh
go install github.com/waasi/fibril/cmd/fibril@latest
fibril doctor
```

`fibril doctor` checks Go and [golangci-lint](https://golangci-lint.run) v2, and shows how to install what's missing.

Each project pins the [Fiber CLI](https://github.com/gofiber/cli), [templ](https://templ.guide) and `fibrillint` in its `go.mod`, so there's nothing else to install.

If your shell can't find `fibril`, add Go's folder for commands to your `PATH`:

```sh
export PATH="$PATH:$(go env GOPATH)/bin"
```

Next, [create your first project](/start/first-project).
