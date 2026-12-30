# Upload files straight to storage

**Context**: projects need to store images, video, audio and other files, up to gigabytes. Fiber reads whole requests into memory. From ERI-72.

**Options**

- Send uploads through the app.
- Send them straight to storage with signed links, behind a `Storage` interface with one adapter per provider.

**Choice**: signed links. The adapters are `disk` for development, `memory` for tests, and `s3` and `gcs`. Every adapter gives a link as a list of parts, each with its own address and exact size, so one client works with all of them. `disk` takes its parts of 2 MB through the app.

- An upload gets a random key under `uploads/` that ends in its size. When its record is saved, the file is copied to a new random key and the upload is deleted. The name that the person's file had is never part of a key.
- A record stores the key, name, size, type and date of its files, never a link or the content.
- A link can be used again until it expires, so the copy takes only the version that was checked.
- Only an upload, or a file the record already has in that field, can be attached. Another record's file can't.
- A file is at most 5 GB, the most that S3 copies in one step.

**When something fails halfway**: the record decides. If it was refused, which a store says with `ErrRefused`, `ErrDuplicate` or `ErrNotFound`, the copies are deleted and the uploads stay, so the form can be sent again. If its result isn't known, such as after a timeout, the copies stay and the log names them. If an old file can't be deleted, the request still succeeds and the log names it. A crash between the copy and the record leaves a file that nothing uses. If two people change the same record in the same instant, it can point to a file that was just deleted. Before deleting a replaced file, the record is read again, which makes that rare. Versions on every record would prevent it, but change `Store` for everyone.

**Why**: memory stays flat whatever the size, and moving to another provider changes no code.

**Revisit when**: files over 5 GB are needed, or records get versions.

**Enforcement**

- `storagetest` is the contract test of every adapter: exact sizes and types, parts, changed files, cleaning and keys.
- `pkgs/storage/files/files_test.go` covers what happens when something fails, and which files can be attached.
- The `depguard` rule `storage-knows-no-other-package` in `.golangci.yml` keeps the package free of the data layer and Fiber conventions.
