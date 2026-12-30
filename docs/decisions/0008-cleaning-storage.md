# Clean storage with the server program

**Context**: uploads that were never saved have to be removed, also where fibril isn't installed. From ERI-72.

**Options**

- A second program, such as `cmd/clean`.
- A task that runs inside every server.
- The server program with the argument `storage:clean`, which cleans and stops.

**Choice**: the argument. `newStorage` in `cmd/server/storage.go` calls `storage.CleanUp`, so cleaning always uses the same adapter and settings as the app. `fibril storage:clean` runs it, and first checks that `cmd/server` makes that call for the storage it uses. In production, a daily job runs the server program with the same argument, or the provider removes old uploads itself with a lifecycle rule.

**Why**: a second program would need its own copy of the adapters. A task in every server would run once per server and hide its failures. An environment variable could stay set by mistake, and then the server would never start.

**Revisit when**: projects get scheduled tasks.

**Enforcement**: `TestCleaningRunsOnlyWhenAsked` in `pkgs/storage/storage_test.go`, `TestCleaningNeedsAServerThatCleans` and `TestCleaningNeedsAStorageThatIsUsed` in `cmd/fibril/storage_test.go`, and the scenario `storage` in `verify/verify.sh`.
