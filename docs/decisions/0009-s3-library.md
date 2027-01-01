# The library for S3 and how it's tested

**Context**: apps keep files in Amazon S3 or a service with the same API, such as Cloudflare R2, Backblaze B2, DigitalOcean Spaces, Wasabi or MinIO. From ERI-72.

**Options**

- Library: AWS's own SDK, `minio-go`, or our own client.
- Uploads: signed `PUT` links, or signed `POST` forms, which R2 and B2 don't support.
- Tests: the `versity/versitygw` server, which is small and free, a stand-in of our own, or a real bucket, which needs an account and keys in CI.

**Choice**: AWS's SDK, imported only by `pkgs/storage/s3`. Files over 16 MB are uploaded in signed parts. CI and `make verify` test the adapter against a fixed version of `versity/versitygw`.

**Why**: fibril already sends emails with this SDK, and AWS maintains its sign-in. An app grows by about 4 MB, and only if it adds the adapter. Signed `PUT` links work with every provider above.

**What to know**: a link works more than once until it expires. The app keeps exactly the version it checked, so a later upload can't replace it. Providers differ in details that the test server can't show, so try a new provider with a real bucket first.

**Revisit when**: a provider that people ask for doesn't work with the SDK, or `versitygw` is no longer maintained.

**Enforcement**: the `depguard` rule `s3-in-one-place` in `.golangci.yml` and `TestS3BehavesLikeAnyStorage` in `pkgs/storage/s3`, which the `storage` job runs in CI, and the scenario `files-s3` in `verify/verify.sh`.
