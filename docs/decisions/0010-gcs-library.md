# The library for Google Cloud Storage and how large files are uploaded

**Context**: apps can keep files in Google Cloud Storage, with videos of several gigabytes uploaded straight from the browser. From ERI-72.

**Options**

- Library: Google's own SDK, or a small client of our own with `golang.org/x/oauth2`.
- Large files: signed parts, as with S3, or Google's resumable uploads.

**Choice**: Google's SDK, imported only by `pkgs/storage/gcs`, and signed parts of 32 MB. The SDK has no calls to start, list and finish an upload in parts, so the adapter makes those itself, with the SDK's credentials.

**Why**: Google maintains its signing and its sign-in without key files. An app grows by about 30 MB, and only if it adds the adapter. With signed parts, the browser and every other client upload the same way to every provider. A resumable upload link works for a week and isn't limited to one size.

**What to know**

- Without a key file, every link takes a call to Google. Links of a list are made 16 at a time.
- Tests use a stand-in that checks signatures as Google documents them. It can't show that Google itself refuses an upload of another size, so the app checks the size again when it saves the record.

**Revisit when**: Google's SDK supports uploads in parts, or the size of the app matters to people who use it.

**Enforcement**: the `depguard` rule `gcs-in-one-place` in `.golangci.yml` and `TestGCSBehavesLikeAnyStorage` in `pkgs/storage/gcs`.
