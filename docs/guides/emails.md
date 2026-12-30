---
description: Write an email, send it from a handler, choose the service that sends it and test it.
---

# Emails

```sh
fibril g mailer welcome
```

This adds `views/mailers/welcome.go`, with the email's data and plain text:

<<< @/snippets/shop/views/mailers/welcome.go

`welcome.templ` has its HTML:

<<< @/snippets/shop/views/mailers/welcome.templ

Projects without HTML pages send plain text only. The first email also adds a `Mailer` to [`Deps`](/concepts/dependencies).

## Send it

Any handler can send an email. This one, for an email called `receipt`, sends it to the person who is signed in:

<<< @/snippets/written/handlers/receipt/send.go

## Choose who sends them

Emails are printed in the console until you choose an adapter. For Amazon SES:

```sh
fibril g mailer --adapter ses
```

Then set `MAILER=ses`, `MAIL_FROM` and `AWS_REGION`. See [Environment variables](/reference/settings#emails).

For another service, add a case to `newMailer` in `cmd/server/mailer.go`:

<<< @/snippets/shop/cmd/server/mailer.go

## Test it

`mailtest.New()` keeps the emails it's given. `typestest.NewDeps()` already uses it. Set your own to read them:

<<< @/snippets/written/handlers/receipt/send_test.go

A project created before v0.5.0 needs a newer fibril first. The command says so and changes nothing.
