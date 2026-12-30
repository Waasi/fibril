---
description: Update the fibril command and a project, and find the versions that need more steps.
---

# Upgrade a project

Existing code keeps working. Commit first, then update the command and the project:

```sh
go install github.com/waasi/fibril/cmd/fibril@latest
go get github.com/waasi/fibril@latest && go mod tidy
make lint
```

Some versions need more. Start with the one after yours and work up:

| Your project is from | Read |
|---|---|
| v0.6.0 | [Next version](/upgrading/next) |
| v0.5.0 | [v0.6.0](/upgrading/v0.6.0) and up |
| v0.4.0 | [v0.5.0](/upgrading/v0.5.0) and up |
| v0.1.1 to v0.3.0 | [v0.4.0](/upgrading/v0.4.0) and up |
| v0.1.0 | [v0.1.1](/upgrading/v0.1.1) and up |

`fibril.lock.json` shows which generated files you edited. No command replaces those without `--force`.
