---
description: What a coding agent finds in a fibril project, and which checks it can use to correct itself.
---

# Working with coding agents

Any coding agent that can run commands can use fibril the way you do:

- **It generates code instead of writing it by hand.** `fibril g` adds handlers, resources, models, migrations, emails and sign-in, and `--dry-run` shows what a command would change.
- **Every project comes with instructions for it.** `AGENTS.md` describes the project's structure and rules. `CLAUDE.md` only imports it, for Claude Code. A fibril skill explains the commands. It's in `.agents/skills/fibril/`, where Codex, Gemini CLI and OpenCode look, with a copy in `.claude/skills/fibril/` for Claude Code.
- **It can correct itself.** [fibrillint](/reference/fibrillint) checks the structure, and its messages say how to fix the problem. `make lint` also fails when an action has no test.

## Limits

These checks only run when someone runs `make lint`. Generated projects have no git hooks and no CI, so add them if you want every commit checked.

If you change the skill, change both copies. The next `fibril g` command says so if they differ.

## These pages as text

[llms.txt](https://gofibril.dev/llms.txt) lists every page with a summary, and [llms-full.txt](https://gofibril.dev/llms-full.txt) has all of them in one Markdown file.
