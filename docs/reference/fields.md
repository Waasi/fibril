---
description: The types you can give a model's fields, and the Go type and form input each one becomes.
---

# Field types

`fibril g model` and `fibril g resource` take fields as `name:type`:

```sh
fibril g resource invoice title:string! total:int company:ref 'notes:text?'
```

| Type | Also written | Go type | Form input |
|---|---|---|---|
| `string`, or no type | | `string` | text |
| `text` | | `string` | text area |
| `int` | `integer` | `int` | number |
| `int32`, `int64` | | the same | number |
| `float` | `float64` | `float64` | number |
| `decimal` | | `data.Decimal` | number |
| `bool` | `boolean` | `bool` | checkbox |
| `time` | `datetime` | `time.Time` | date and time, in UTC |
| `id` | `objectid` | `data.ID` | text |
| `map` | `json` | `map[string]any` | JSON |
| `any` | | `any` | JSON |
| `ref`, as in `company:ref` | `references`, `belongs_to` | `CompanyID data.ID`, indexed | select, filled from the other model |
| `[]string`, `[]ref` and so on | | a slice | a list with add and remove |
| `{street,zip:string?}` | | a struct | a group of fields |
| `[]{product:ref,qty:int!}` | | a slice of structs | rows with add and remove |

## Required and optional

End a field with `!` if it's required. That also refuses `0`, an empty list and an unchecked box. End it with `?` if it's optional.

Put fields that contain `?`, `[]` or `{}` in single quotes, or the shell changes them.

## References

Generate the models a resource refers to first. Otherwise its form asks for an ID instead of showing a select.

Past 200 records, the select becomes an input that suggests the first 200 and takes the ID of any other.

## Updates and limits

An update changes only the fields that were sent, also inside `{...}`. Lists are replaced whole.

A request can hold up to 1000 rows and list values, and JSON up to 20 levels deep.
