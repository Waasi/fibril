---
description: Where password hashes are kept, how to choose the algorithm, and how to bring hashes from another system.
---

# Passwords

Passwords aren't on the user. Their hashes are in a collection of their own, `passwords`, where each one has the `_id` of its user. That way, a page, a JSON answer or a log line that shows a user can't leak a hash.

To look one up in `mongosh`:

```js
db.passwords.findOne({ _id: db.users.findOne({ email: "ada@example.com" })._id })
```

Deleting a user through `deps.Models.Users()` also deletes their password, their links to reset it and their sessions. Deleting the document directly in the database doesn't.

## Choose how passwords are hashed

Set `PASSWORD_ALGORITHM` in `.env`:

| Value | When to use it |
|---|---|
| `argon2id` | The default |
| `bcrypt` | To share passwords with another system that uses it. It only reads 72 bytes, so longer new passwords are refused |
| `pbkdf2-sha256` | If a rule you have to follow asks for PBKDF2 |

You can change it at any time. Passwords keep working, because each hash says how it was made. People move to the new algorithm the next time they sign in, except with a password that bcrypt can't read whole: it keeps its old hash.

Until everyone has moved, sign-in can take a different time for people with an old hash, which hints that an email has an account.

If you run several servers, update fibril on all of them before you change the setting. A server with v0.5.0 can't read the new hashes, so going back to that version locks people out until they reset their password.

## Change the cost

Set `Cost` in `password.Settings` in `cmd/server/authentication.go`. A cost only fits its own algorithm.

For `bcrypt` and `pbkdf2-sha256`, it only has `Passes`: bcrypt's cost, 12 by default, or the number of iterations, 600,000 by default.

## Bring people from another system

Create the users, then save their bcrypt hashes, which start with `$2a$`, `$2b$` or `$2y$`:

<<< @/snippets/written/cmd/import/main.go#import

People sign in with the password they had.
