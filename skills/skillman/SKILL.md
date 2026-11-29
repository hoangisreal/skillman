---
name: skillman
description: Select and manage project skills from the user's local Skillman library. Use for stack-based recommendations, project packs, importing a chosen GitHub source, installation previews, and tracked updates.
---

# Managing project skills with skillman

Skills live in a cold library (`$SKILL_LIBRARY`, default `~/skill-library`) that no agent scans. A project gets
real copies in `.agents/skills/<name>/` (Codex, OpenCode), a link in `.claude/skills/<name>` (Claude Code) and a
record in `.agents/skill-manifest.json`. Always go through `skillman` so the manifest stays correct.
Commands are non-interactive (with `--json`, `setup` never asks); add `--json` to read results reliably.
The library is created on first use. `skillman help <command>` shows options.

## Choose skills for this project
Start with one call to **`skillman recommend -C <project> --brief --json`**. For a specific task, add
`--task "<keywords>"`. Translate Vietnamese requests into a few catalog keywords, such as `vue test`
or `postgres migration`. Omit the task for a cross-stack selection. In a new folder, use `--stack <id>`
for a stack the user has chosen, repeating it for multiple stacks. If the stack is open, offer the local
`@core` pack as a starting point.

Show the shortlisted names with their source, stack evidence file, matched keywords, project state
and added description tokens. Evidence `library` means the skill fits the task but lies outside the
project's detected stacks; say so. Lead with task fit and reuse an existing matching project copy when
available. Describe any budget warning alongside the relevant choice. Use `info <name> --json` or
`info <name> --body --json` when a decision needs more detail. If the shortlist is empty and `upstream` lists
candidates, offer their `preview_args` dry-run (it shows the license, audit level and token cost) and import only
what the user approves. Without a task those candidates are the detected packs' skills: offer
`skillman setup -C <project> --json` first (a plan; nothing changes) and apply it with `--yes` once approved.
Otherwise say which capability is missing locally.

After the user chooses, run `skillman add -C <project> <chosen names> --dry-run --json` using the exact
project path returned. Check preview `ok`, each `action` and its project-relative `targets`. Install the
approved names with the same arguments without `--dry-run` and report the
actual results. Check `status -C <project> --json` and `verify -C <project> --json`.

## Set up a new project
`skillman setup -C <project> --json` plans the detected packs: each skill is `present`, `install` (from the
library), `import` (with the pinned `source` repo and commit) or `unavailable` (with `detail`), plus
`added_tokens` against `budget`. Show the plan; with approval run it again with `--yes`. Pass `--pack <name>`
(repeatable) to set up fewer packs, especially when `budget_after` exceeds `budget`. Report `library` items with
`action: failed` and their `detail` (missing license, audit findings).

## Import a supplied GitHub source

`skillman add <owner/repo>[@ref] -C <project> --skill <name> --dry-run --json` imports and installs one source in a
single step; the preview reports `added_tokens` and `budget_after`. `@ref` takes a branch, tag or commit (7+ hex
digits). Use `skillman import <source> --list --json` to read names, directories and descriptions. Preview the
selection with `--skill <name> --dry-run --json`, repeating `--skill` for multiple choices. Include
`-C <project>` when a project copy is requested. With approval, pass `apply_args` as arguments to
`skillman` to import the reviewed commit. Report library and project outcomes separately. If project
installation failed, use `retry_args` after resolving the reported cause.

## Choosing the tool
- “Which skills from my library suit this repo?” uses Skillman. Local recommendations work offline.
- “Find a better skill on GitHub” calls for external discovery (e.g. find-skills). If a source is chosen for a
  Skillman-managed project, import it into the library first and use Skillman to track its installation.
- Personal Codex skill installation belongs to its skill-installer. An ordinary request to write code or tests
  uses the agent's existing capabilities.
- If the local shortlist is empty, explain what is missing and offer `skillman setup -C <project> --json`.
  Import other sources on request.
- For an untracked project copy, show its status and diff before offering to adopt it.
- Explicit selection: `$skillman` in Codex CLI or `/skillman` in Claude Code.

## Inspect
- `skillman status --json` — state per skill: ok, outdated, modified, conflict, untracked, missing, orphan.
- `skillman status --agents --json` — locations and duplicates by client. Add `--include-global` when checking personal skills.
- `skillman doctor --json` — links, shadowing by global skills, token budget, packs with missing skills.
- `skillman audit . --json` — offline risk scan (hooks, download-piped-to-shell, credential reads, broad
  `allowed-tools`, symlinks, executables). `skillman verify .` is the CI check (needs no library).

## Change
- Refresh outdated copies: `skillman update [skills…]`; show the change first with `skillman diff <skill>`.
- Keep a deliberate local edit: `skillman pin <skill>`. Remove: `skillman remove <skill|@pack>` (to trash,
  `skillman trash list`). Track pre-existing copies: `skillman adopt`.
- Group skills for reuse: `skillman pack create <name> <skills…> -d "<description>"`, `pack add|rm <pack> <skills…>`.
- A project-specific skill: `skillman new <name> --project -d "<description>"`, then edit it and record the edit
  with `skillman update <name>`. It stays in this project's `.agents/skills`, out of the shared library.

## Rules
- Ask the user before `add`ing more than a handful of skills, before changing packs or the library, and before
  committing. Never copy, edit or delete files under the library's `skills/` by hand; never point an agent at it.
- Upstream updates are the user's call. `skillman library check --json` is read-only and safe; `library apply`,
  `library auto-safe` and `--allow-risky` change the library: ask first.
- Report `audit` findings with level `review`/`error` to the user instead of silently "fixing" third-party skills.
- Commit `.agents/skills`, `.claude/skills` and `.agents/skill-manifest.json` together, with the user's consent.
