---
description: Accept images, audio, video and other files, upload them straight to storage and choose where they're kept.
---

# File storage

```sh
fibril g resource episode title:string! 'cover:image?' audio:audio! 'clips:[]video'
fibril db:migrate
fibril server
```

Open `/episodes/new` and pick a file. The form uploads it with a progress bar, and the episode's page shows the image and plays the audio and video.

Files go straight from the browser to the storage, so a 2 GB video doesn't use the app's memory. In development, the storage is the folder `storage/`. In tests, it's in memory.

[Field types](/reference/fields#files) lists the formats and sizes each type accepts, and how to change them.

## How it works

1. The page asks the app for a link, with the field, name, type and size of the file. The app refuses files that don't fit.
2. The browser sends the file to the storage with that link. It works for 15 minutes, or longer for large files, and only for that type and size.
3. The form sends the file's key. The app checks the real size and content, moves the file to its final place and saves the record.

If you replace a file or delete its record, the app deletes the old file once the change is saved.

The app creates, updates and deletes records through `files.New`, which does all of this. Use it in your own handlers too. Records deleted directly through `deps.Models` leave their files in the storage:

<<< @/snippets/media/handlers/episode/create_episode.go

## Upload from an app

Mobile apps and other clients take the same three steps. The route for links has the same access rules as the resource's other routes. First, `POST /episodes/uploads`:

<<< @/snippets/uploads/link-request.json

For a file in a list, add its position, such as `clips[0]`. The app answers with a 201 and the link:

<<< @/snippets/uploads/link-answer.json

If the file doesn't fit, it answers with a 422:

<<< @/snippets/uploads/refused-answer.json

Large files have several parts. Send each one to its `url`, with its `method` and `headers` and those bytes of the file:

<<< @/snippets/uploads/upload.js

Then create or update the record with the keys, such as `POST /episodes`:

<<< @/snippets/uploads/record-request.json

The answer has the details of each file and a `url` to open it. For lack of space, only the cover is shown:

<<< @/snippets/uploads/record-answer.json

To keep a file in an update, leave its field out or send back its key.

## Keep files in a bucket

Production needs a storage that every copy of the app can reach.

### Amazon S3, Cloudflare R2 and others like them

```sh
fibril g storage --adapter s3
```

Set `STORAGE=s3` and the [settings of the bucket](/reference/settings#files). The same adapter works with Backblaze B2, DigitalOcean Spaces, Wasabi and MinIO: set `STORAGE_ENDPOINT` to the address they give you.

Keep the bucket private. Let browsers upload to it from your site, with this `cors.json`:

<<< @/snippets/uploads/s3-cors.json

Let it remove uploads that were never saved, with this `lifecycle.json`:

<<< @/snippets/uploads/s3-lifecycle.json

```sh
aws s3api put-bucket-cors --bucket my-bucket --cors-configuration file://cors.json
aws s3api put-bucket-lifecycle-configuration --bucket my-bucket --lifecycle-configuration file://lifecycle.json
```

For another provider, add `--endpoint-url`, or use its dashboard.

On AWS, the app needs `s3:GetObject`, `s3:PutObject`, `s3:DeleteObject`, `s3:AbortMultipartUpload` and `s3:ListMultipartUploadParts` on the files, and `s3:ListBucket` and `s3:ListBucketMultipartUploads` on the bucket.

### Google Cloud Storage

> This adapter is experimental. It has only been tested against a stand-in for Google, not a real bucket. Try uploads, playback and deletes with your own bucket before you use it in production.

```sh
fibril g storage --adapter gcs
```

Set `STORAGE=gcs` and `STORAGE_BUCKET`. The bucket needs the same two things. This is its `cors.json`:

<<< @/snippets/uploads/gcs-cors.json

And its `lifecycle.json`:

<<< @/snippets/uploads/gcs-lifecycle.json

```sh
gcloud storage buckets update gs://my-bucket --cors-file=cors.json
gcloud storage buckets update gs://my-bucket --lifecycle-file=lifecycle.json
```

Give the app's service account the role Storage Object Admin on the bucket. Without a key file, also give it the role Service Account Token Creator on itself, so it can sign links. Each link then takes a call to Google, so a key file is faster.

### Another provider

Write a type with the methods of `storage.Storage`, test it with `storagetest.Run`, and add a case for it to `openStorage` in `cmd/server/storage.go`:

<<< @/snippets/media/cmd/server/storage.go

`make lint` keeps the libraries of providers out of handlers and views, so `STORAGE` can switch between them without code changes. Files aren't copied from one storage to the other.

## Remove uploads that were never saved

If the bucket has no rule for it, run the server program every day with this argument:

```sh
./server storage:clean
```

In development, `fibril storage:clean` does the same.

## Public files

Links to files expire after 6 hours. For files that anyone may see, such as an avatar, add `public` to the field's `file` tag, as in `file:"image,public"`. Their link, such as `/storage/public/<key>`, never changes, and the app redirects it to the file.

To serve them without the app, set `STORAGE_PUBLIC_BUCKET` to a bucket that anyone can read and `STORAGE_PUBLIC_URL` to its address.

Changing a field to public, or back, only affects new files.

## Test it

`typestest.NewDeps()` keeps files in memory. `filestest` from `github.com/waasi/fibril/pkgs/storage/files/filestest` uploads a sample for each field of a record. The tests that fibril writes for a resource use it.
