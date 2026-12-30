# How long storage links live

**Context**: anyone who has a signed link can use it until it expires. From ERI-72.

**Options**

- Upload links that always live 15 minutes, or longer ones for large files.
- Links to view a file that live 1 hour, or longer.

**Choice**: upload links live 15 minutes, or as long as the file takes at 4 Mbit/s if that's longer: about 72 minutes for 2 GB. Links to view a file live 6 hours. `STORAGE_UPLOAD_LIFETIME`, `STORAGE_VIEW_LIFETIME` and `STORAGE_CLEAN_AFTER`, when unfinished uploads are removed, change this.

**Why**: with 15 minutes, 2 GB needs 19 Mbit/s. A player asks for the next part of a video while it plays, so a short link stops a long or paused video.

**Revisit when**: links can be renewed while a page is open.

**Enforcement**: `TestSettingsHaveDefaults`, `TestInvalidSettingsNameTheSetting` and `TestLinksForLargeFilesLiveLonger` in `pkgs/storage/storage_test.go`.
