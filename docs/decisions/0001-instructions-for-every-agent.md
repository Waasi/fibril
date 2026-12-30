# Write a project's instructions for every coding agent

**Context**: generated projects had their instructions in `CLAUDE.md` and their skill in `.claude/skills/`, which other agents don't read. From ERI-68.

**Options**

- Keep the files of Claude Code only.
- Write one set of files per agent.
- Write `AGENTS.md` and `.agents/skills/fibril/`, and let `CLAUDE.md` import `AGENTS.md`.

**Choice**: the last one, with an identical copy of the skill in `.claude/skills/fibril/`. It is a copy and not a symlink, so it works on Windows and in zip downloads.

**Why**: many agents read `AGENTS.md`, and the text is written once. Claude Code only finds skills in `.claude/skills/`. Its documentation recommends the import, because it may not open a file that `CLAUDE.md` only mentions.

**Revisit when**: Claude Code reads `.agents/skills/`, which makes the copy unnecessary.

**Enforcement**: `TestEveryProjectHasInstructionsForEveryAgent` and `TestInstructionsNameNoAgent` in `pkgs/generator/scaffold/instructions_test.go`.
