---
description: The settings in fibril.json, and what fibril.lock.json is for.
---

# fibril.json

`fibril.json` tells the commands and `fibrillint` about the project. This is the one of a project with a database and sign-in:

<<< @/snippets/members/fibril.json

| Key | What it is |
|---|---|
| `formats` | The project's [view formats](/concepts/formats): `html`, `json` and `xml` |
| `db` | The database: `mongo`, or left out if there is none |
| `publicWrites` | The routes that change data and that anyone may use, even signed out. See [Routes and access](/guides/routes#public-routes-that-change-data) |

You can edit it. If you add `html` or `json` to `formats` in a project with sign-in, run `fibril g auth` again to add the missing part.

## fibril.lock.json

`fibril.lock.json` holds checksums of generated files. They show which files you edited, so that a command never replaces your changes without asking. Don't edit it.

Commit both files.
