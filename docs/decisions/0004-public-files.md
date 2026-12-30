# Redirect the permanent links of public files

**Context**: files are private and their links expire, but a field such as an avatar needs a link that lasts. From ERI-72.

**Options**

- The app answers a permanent address with a redirect to a fresh signed link.
- Public files go to a second, public bucket with its own address.

**Choice**: the redirect, at `/storage/public/<key>`. `STORAGE_PUBLIC_URL` replaces it with the address of a public bucket or CDN. Public files have keys under `public/`, private ones under `files/`. Changing a field between public and private only affects new files.

**Why**: it works the same with every provider, with one private bucket and nothing to set up. Cloudflare R2 can only make whole buckets public.

**Revisit when**: a redirect per view costs too much in most projects, which would make the second bucket the better default.

**Enforcement**: `TestPrivateFilesHaveNoPermanentLink` and `TestPublicFilesHaveAPermanentLink` in `pkgs/storage/storage_test.go`, and `TestPublicFilesAreKeptApart` in `pkgs/storage/files/files_test.go`.
