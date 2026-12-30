---
description: Let mobile apps, other servers and single-page sites sign in with tokens.
---

# Sign-in for apps

If `fibril.json` lists `json`, apps can sign in too. The same addresses answer `Accept: application/json` with tokens instead of a cookie:

```sh
curl -X POST localhost:3000/sign-in -H 'Accept: application/json' -H 'Content-Type: application/json' \
  -d '{"email":"ada@example.com","password":"correct horse battery"}'
```

## Use the tokens

- Send the `accessToken` as `Authorization: Bearer <token>`. It lasts 15 minutes.
- `POST /refresh` with `{"refreshToken":"..."}` returns a new pair and ends the old one. Using an old refresh token again after a few seconds signs out everyone who had it.
- `POST /sign-out` with either token ends both.

## Projects without pages

A project with only `json` gets no pages, page templates or cookies. Signed-out requests get a 401, never a redirect.

The email that resets a password links to `/reset-password` at `FRONTEND_URL`, the address of your app or site. That page sends the link's `token` and the new `password` to `POST /reset-password`.

## Who can call it

Mobile apps, other servers and sites at the API's own address can call it. Browsers can't call it from a site at another address: put both behind the same address with a proxy.

## Settings

The keys and lifetimes are in `.env`. See [Tokens for apps](/reference/settings#tokens-for-apps). In production, use a `TOKEN_KEY` of its own:

```sh
openssl rand -base64 32
```

If you add `html` or `json` to `fibril.json` later, run `fibril g auth --provider password` again. It adds the missing part, and stops if you changed a file that needs a new version.
