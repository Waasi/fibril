---
description: What happens when a handler returns an error, and which status each one gets.
---

# Errors

A handler returns its errors. The app answers with a page from `views/errorpages/`, or the same in JSON, and logs the unexpected ones:

| Status | When |
|---|---|
| 404 | The record doesn't exist |
| 406 | The route doesn't have the format |
| 400 | The request can't be read |
| 422 | A form or JSON breaks the model's rules. The form is shown again with messages |
| 500 | Anything else, panics included |

To answer with another status, return one of Fiber's errors, such as `fiber.ErrForbidden`.

`routers/app.go` connects the error pages to the app:

<<< @/snippets/shop/routers/app.go

Change how errors look in `views/errorpages/`.
