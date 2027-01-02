---
description: Every environment variable a fibril project reads, and what it does.
---

# Environment variables

Projects with a database have a `.env` file, which isn't committed, and a `.env.example`, which is. A variable that is already set in the environment wins over `.env`.

## Server

| Variable | What it is |
|---|---|
| `ADDRESS` | Where the server listens. By default, `:3000` |

## Database

| Variable | What it is |
|---|---|
| `MONGO_URI` | The address of MongoDB. At first, `mongodb://127.0.0.1:27017` |
| `MONGO_DB` | The name of the database |

## Emails

| Variable | What it is |
|---|---|
| `MAILER` | The adapter that sends [emails](/guides/emails): `console` prints them, and `ses` sends them after `fibril g mailer --adapter ses` |
| `MAIL_FROM` | The address emails come from, for `ses` |
| `AWS_REGION` | The AWS region, for `ses` |

## Files

Only projects with a [storage](/guides/storage), from `fibril g storage`, read these.

| Variable | What it is |
|---|---|
| `STORAGE` | The adapter that keeps files: `disk` keeps them in the folder `storage/`, `s3` and `gcs` in a bucket. Without it, the server doesn't start |
| `STORAGE_UPLOAD_LIFETIME` | How long a link to upload a file works. By default, `15m`. Large files get longer |
| `STORAGE_VIEW_LIFETIME` | How long a link to view a file works. By default, `6h` |
| `STORAGE_CLEAN_AFTER` | When `fibril storage:clean` removes an upload that was never saved. By default, `24h` |
| `STORAGE_PUBLIC_URL` | The address of a public bucket or CDN for public files, such as `https://media.example.com`. Without it, the app redirects to them |

With `STORAGE=s3`, the app also reads these:

| Variable | What it is |
|---|---|
| `STORAGE_BUCKET` | The name of the bucket |
| `STORAGE_REGION` | The region of the bucket, or `auto` for Cloudflare R2. By default, `AWS_REGION` |
| `STORAGE_ENDPOINT` | The provider's address, such as `https://<account>.r2.cloudflarestorage.com`. Leave it out for AWS and Google Cloud |
| `STORAGE_ACCESS_KEY_ID` | The provider's access key. Without it, credentials come from the usual places of AWS, such as `AWS_PROFILE` or the role of the machine |
| `STORAGE_SECRET_ACCESS_KEY` | The secret that belongs to that key |
| `STORAGE_PUBLIC_BUCKET` | Another bucket for the files of public fields. Without it, they go in `STORAGE_BUCKET` |

With `STORAGE=gcs`, which is [experimental](/guides/storage#google-cloud-storage), the app reads `STORAGE_BUCKET`, `STORAGE_PUBLIC_BUCKET` and these:

| Variable | What it is |
|---|---|
| `GOOGLE_APPLICATION_CREDENTIALS` | The path to the key file of a service account. Leave it out on Google Cloud, where the app uses its own service account |

## Sign-in with a password

| Variable | What it is |
|---|---|
| `APP_URL` | The address of the app, for links in emails. It must start with `https://`, except on localhost. Without pages, it's the address of the API, which its tokens name as their issuer |
| `FRONTEND_URL` | Only without pages: the address of your app or site, for the link that resets a password. It must start with `https://`, except on localhost |
| `PASSWORD_ALGORITHM` | How [passwords](/guides/passwords#choose-how-passwords-are-hashed) are hashed: `argon2id`, `bcrypt` or `pbkdf2-sha256` |
| `TRUSTED_PROXIES` | The addresses of the proxies in front of the app, such as `10.0.0.0/8`, separated by commas. Without them, everyone behind a proxy shares the same limits |

## Tokens for apps

Only projects with [sign-in for apps](/guides/sign-in-apps) read these.

| Variable | What it is |
|---|---|
| `TOKEN_KEY` | Signs the tokens. `.env` gets a random one. Use another in production: `openssl rand -base64 32` |
| `TOKEN_ALGORITHM` | `hs256`, or `eddsa` or `rs256` with a private key in PEM format, whose public key is then at `/.well-known/jwks.json` |
| `TOKEN_KEY_ID` | Names the key. By default, a name derived from the key |
| `TOKEN_PREVIOUS_KEY` | The key you replaced. Its tokens are accepted while it's set |
| `TOKEN_PREVIOUS_KEY_ID` | The name of the key you replaced |
| `TOKEN_LIFETIME` | How long an access token lasts, such as `15m` |
| `TOKEN_GRACE` | How long a used refresh token still returns the same answer, for requests sent twice, such as `10s` |
| `TOKEN_SESSION_CHECK` | `always` ends access tokens as soon as their session ends. `refresh` lets them expire, and reads the database less |

## Sign-in with Clerk

Copy these from [Clerk's dashboard](https://dashboard.clerk.com).

| Variable | What it is |
|---|---|
| `CLERK_ISSUER` | The Frontend API URL, such as `https://your-app.clerk.accounts.dev` |
| `CLERK_SECRET_KEY` | The secret API key |
| `CLERK_PUBLISHABLE_KEY` | The public API key, of the same Clerk instance as the secret one. Projects without pages don't need it |
| `CLERK_WEBHOOK_SECRET` | The signing secret of the webhook. Without it, webhooks are refused |
| `CLERK_AUTHORIZED_PARTIES` | The addresses of the pages where people sign in, separated by commas. Tokens made for other pages are refused |
| `CLERK_ACCEPT_MISSING_PARTY` | `true` also accepts tokens that name no page. Only set it if your apps need it |

The server notices if one key is for testing and the other for production, but not a secret key of another instance of the same kind.

## Tests

| Variable | What it is |
|---|---|
| `FIBRIL_TEST_MONGO_URI` | The MongoDB that tests of stores use, each with a database of its own that is deleted afterwards. By default, the one at `MONGO_URI` |
| `FIBRIL_TEST_MONGO_REQUIRED` | If it's set, tests that need a database fail without one instead of being skipped. `make verify` sets it |
