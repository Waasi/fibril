# Refuse to start without STORAGE

**Context**: `STORAGE` picks the adapter that keeps files. A server can start without it. From ERI-72.

**Options**

- Keep files on disk and say so in the log, as emails are printed without `MAILER`.
- Refuse to start.

**Choice**: refuse to start, and say how to set it. `fibril g storage` writes `STORAGE=disk` to `.env` and `.env.example`, so development works right away.

**Why**: many hosts erase the disk on every deploy. Files that people uploaded would disappear days later, and a line in the log is easy to miss. An email that wasn't sent can be sent again. A lost file can't be restored.

**Revisit when**: projects have a setting that says whether they run in production.

**Enforcement**: the scenario `storage` in `verify/verify.sh` starts a generated server without `STORAGE`. `TestStorageIsConnectedOnce` in `cmd/fibril/storage_test.go` checks both files.
