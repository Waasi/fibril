# Limits and types of file fields

**Context**: each field accepts certain types up to a size, and the content must match the type it claims. From ERI-72.

**Options**

- For limits: a tag in the model, or a Go method per model.
- For types: `github.com/gabriel-vasile/mimetype`, or a table of our own. Go's `http.DetectContentType` doesn't know M4A, FLAC or AVIF.

**Choice**: a tag, such as `file:"image,max=5MB,types=image/png|image/webp,public"`, and `mimetype`, which was already an indirect dependency. A wrong tag stops the app when it starts.

Some formats look alike: MP4 video and M4A audio, or Word documents and zip files. The claimed type is accepted if the content is one of its look-alikes, and refused otherwise. Web pages and SVG drawings aren't accepted by default, because they can run scripts.

**Why**: the tag sits next to `validate` and is easy to find. Limits that depend on other data don't fit in it, and belong in the handler.

**Revisit when**: `mimetype` is no longer maintained, or projects need limits that a tag can't express.

**Enforcement**: the `depguard` rule `file-types-in-one-place` in `.golangci.yml`, `pkgs/storage/files/rules_test.go` and `pkgs/storage/files/types_test.go`.
