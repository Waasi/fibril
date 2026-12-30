---
description: How a project answers in HTML, JSON and XML, and how to change its formats.
---

# View formats

A project answers in the formats you chose when you created it, HTML and JSON by default:

```sh
fibril new api --formats json
```

`fibril.json` lists them, and new actions get a view for each. The request's `Accept` header decides which one is used. A request for a format the route doesn't have gets a 406.

Each format is a function whose name ends in it, such as `IndexHTML` and `IndexJSON`, in a file of its own:

<<< @/snippets/demo/views/orders/json.go

templ is only added to projects with `html`.

## Change the formats

- For a single action, pass `--formats`:

  ```sh
  fibril g handler report index --formats json,xml
  ```

- For new actions, edit `formats` in [`fibril.json`](/reference/config). If you add `html`, `fibril g resource` says how to set templ up, then adds the HTML error pages too.
- For an action without views, use `--skip-views`:

  ```sh
  fibril g handler hook receive --skip-views
  ```

Resource pages, from `fibril g resource`, are in HTML and JSON only.
