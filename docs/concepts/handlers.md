---
description: What an action does, how it saves forms, and how views stay separate from it.
---

# Handlers and views

A handler reads the request, gets data through [`Deps`](/concepts/dependencies) and renders a view. Each action is a function in a file of its own. This one lists invoices:

<<< @/snippets/shop/handlers/invoice/list_invoices.go

`conventions.Render` answers in the format the request asks for. See [View formats](/concepts/formats).

An action returns its errors instead of answering with them. See [Errors](/concepts/errors).

## Forms

`forms.Submit` reads a form or JSON, checks the model's rules and saves it. If something is wrong, it shows the form again with what was typed and a message at each field:

<<< @/snippets/shop/handlers/invoice/create_invoice.go

The text next to the address in `conventions.Redirect` is a notice. The next page shows it once.

## Views

A view is a function that takes data and returns output. It doesn't know about the request, the database or `Deps`, so you can test it on its own.

HTML views use [templ](https://templ.guide), so a mistake in a template fails the build. This is the page of an order:

<<< @/snippets/demo/views/orders/html.templ

In a project with a database, `views/components/` has the layout, form fields, pagination and messages that pages share.
