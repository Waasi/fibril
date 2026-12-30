---
description: Use Clerk's sign-in forms and keep a local user for each Clerk user.
---

# Sign-in with Clerk

> [!WARNING]
> This has only been tested against a stand-in for Clerk, not a real account. Test it before you use it in production.

```sh
fibril g auth --provider clerk
```

This adds `/sign-up`, `/sign-in` and `/sign-out` with [Clerk](https://clerk.com)'s forms, and keeps a local `User` for each Clerk user. `RequireUser` and `CurrentUser` work the same way as with [passwords](/guides/sign-in).

## Set it up

1. Copy the settings from [Clerk's dashboard](https://dashboard.clerk.com) to `.env`. [Environment variables](/reference/settings#sign-in-with-clerk) explains each one.
2. In the dashboard, add a webhook to `/webhooks/clerk` for `user.created`, `user.updated` and `user.deleted`, and put its signing secret in `CLERK_WEBHOOK_SECRET`.
3. Run `fibril db:migrate`.
4. In production, set `CLERK_AUTHORIZED_PARTIES` to the address of the site where people sign in.

## Users

Users are also created on their first request, but only the webhook updates and deletes them. `User.Email` is their primary email, and stays empty until they verify it.

## Pages

Clerk's cookie lasts about a minute, and Clerk's script renews it while a page that uses `components.Page` is open. Someone who comes back later, or from another page, passes through `/sign-in` and returns by themselves. A form sent after the cookie expired isn't saved, and has to be filled in again.

## Apps

Apps sign in with Clerk's own libraries and send Clerk's session token as `Authorization: Bearer <token>`. A project with only `json` gets no pages, ignores Clerk's cookie and needs no `CLERK_PUBLISHABLE_KEY`.

## Tests

`clerktest.New()` replaces Clerk in tests, so they need no account or network.
