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
| `image` | | `data.File` | file, up to 10 MB |
| `audio` | | `data.File` | file, up to 200 MB |
| `video` | | `data.File` | file, up to 2 GB |
| `file` | | `data.File` | file, up to 50 MB |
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

## Files

```sh
fibril g resource episode title:string! 'cover:image?' audio:audio! 'clips:[]video'
```

The browser uploads straight to the app's storage. The record keeps only the file's key, name, size, type and upload time. The first field with a file also sets up the storage, as [`fibril g storage`](/reference/commands#fibril-generate-storage) does.

Each type accepts the usual formats:

| Type | Formats | Shown as |
|---|---|---|
| `image` | JPEG, PNG, WebP, GIF, AVIF | the image |
| `audio` | MP3, M4A, AAC, WAV, Ogg, FLAC, WebM | a player |
| `video` | MP4, WebM, MOV | a player |
| `file` | PDF, Word, Excel, PowerPoint, OpenDocument, text, CSV, Markdown, ZIP | a link that downloads it |

Change a field's limits in the `file` tag of its model:

```go
Cover *data.File `json:"cover" bson:"cover,omitempty" file:"image,max=5MB,types=image/png|image/webp,public"`
```

- `max` is a size in KB, MB or GB, up to 5 GB.
- `types` lists the only types to accept.
- `public` gives new files a permanent link that anyone can open. Other files have links that expire.

The app checks a file's size and content when the record is saved. It deletes a file that doesn't fit and shows the error next to the field.

## Updates and limits

An update changes only the fields that were sent, also inside `{...}`. Lists are replaced whole.

A request can hold up to 1000 rows and list values, and JSON up to 20 levels deep.
