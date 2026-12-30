---
description: Move a project from passwords to Clerk or back, and what happens to the people who have an account.
---

# Switch sign-in providers

Run the command with the other provider. Commit first, and look at what would change:

```sh
fibril g auth --provider clerk --dry-run
fibril g auth --provider clerk
fibril db:migrate
```

Your handlers, policies and views stay as they are, because `RequireUser` and `CurrentUser` work the same way with both. The command replaces the sign-in files, the wiring and the settings, and lists what it did. It adds a migration, so run `fibril db:migrate` before you start the server.

## What happens to people

Everyone has to sign in again. Accounts stay:

| | What happens |
|---|---|
| To Clerk | On their first sign-in, people get the account that has the email Clerk verified. Password sign-up doesn't check emails, so an account made with someone else's address goes to the owner of that address. Someone who verifies their email only later starts with a new account, and the server logs it |
| To passwords | People who used Clerk set a password with "forgot password", which needs an email on their account. A password they had before Clerk doesn't work anymore, since someone else may have set it. People who never used Clerk keep theirs |

## When it stops

The command stops before it writes anything if:

- you changed a sign-in file that has to be replaced or deleted. `--force` does it anyway
- your `User` doesn't fit the new provider: it says what to change
- one of your files has a name that the new provider needs

Then it compiles the project. If your code still uses something that only the old provider has, such as `Auth.Passwords`, it shows the compiler's errors and puts every file back as it was. To keep the new files and fix your code afterwards, pass `--skip-check`.

If you stop it with Ctrl-C, it puts the files back too. If it's killed halfway, run it again and check your code with `go vet ./...`.

## Settings

Settings are removed from `.env.example` if nothing reads them anymore. `.env` only gets new ones, so you can switch back without losing a key.
