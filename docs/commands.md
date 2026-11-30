# Command reference

skillman is one binary. Run without arguments it opens the TUI; with a command it runs non-interactively. Every
command that reads data takes `--json`, and `skillman help <command>` prints its options.

| Entry point | What it is |
|---|---|
| `skillman [dir]` · `skillman tui [dir]` | The terminal UI (default project: git root of the current dir) |
| `skillman <command> …` | Everything else, scriptable |
| `skill-add …` | A link to the binary that keeps the old syntax: `skill-add [@pack] [name] … [dir]`, `--suggest`, `--packs`, `--list` |
| `skill-search <words>` | A link that prints `name [tags] description` like before |

Exit codes: `0` success, `1` a check failed or an item could not be processed, `2` usage error. Unknown flags and missing option values exit before execution. Use `-h` or `--help` anywhere before `--` to see command help.

## Find skills

| Command | Description |
|---|---|
| `recommend [dir] [--stack ID]… [--task words] [--limit N] [--extra N] [--brief] [--json]` | Up to N local choices (default 5) with evidence, matching keywords, state and estimated added tokens. Repeated or comma-separated stack IDs select the recommendation scope and work in an empty project. Without stack evidence or a declaration, recommendations use the local `@core` pack. With `--task`, skills outside the detected stacks (or outside `@core` when none is detected) are ranked too, with evidence `library` or `project`. Skills tracked with `--project` use their local description and add zero install tokens. A stack match wins over an equally good match elsewhere, `install_args` leaves off-stack choices out when a stack match is shortlisted, and declared stacks keep the scope closed. `--extra` controls the additional skills per detailed group. When nothing local fits, `upstream` lists import candidates: for a task, catalog skills whose name carries a task word; without a task, the detected packs' missing skills, each with commit-pinned `preview_args` (`add <repo>@<commit> --skill …`). |
| `suggest [dir] [--json]` | Packs for the project's stack and the file that triggered each |
| `search <words…> [--domain D] [--stack S] [--limit N] [-C dir] [--json]` | Ranked search (exact name, name prefix, name, description, source) |
| `info <skill> [--body] [-C dir] [--json]` | Description, source and commit, domain/stacks, packs, tokens, validation findings, state in the project. For a project-only skill, `--body` reads the project copy |
| `browse [--domain D] [--stack S] [-C dir] [--json]` | Skills grouped by domain › stack; ★ marks stacks of the project |
| `taxonomy [--default] [--json]` | The merged taxonomy; `--default` prints the built-in YAML |

Search syntax (TUI and CLI): plain words must all match · `-word` excludes · `tag:web` · `src:redis` · `pack:core` ·
`domain:backend` · `stack:vue` · `nopack` (in no stack pack) · `installed` · `notinstalled`.

## Project commands

`-C dir` sets the project (default `.`); most also accept the directory as a positional argument.

| Command | Description |
|---|---|
| `setup [dir] [--pack P]… [--dry-run] [--yes] [--allow-risky] [--json]` | Set up a project in one step. Plans the detected packs (or `--pack`): each skill is `present`, `install` (from the library), `import` (from the upstream repo and commit the catalog pins) or `unavailable`, with the description tokens it adds. Shows the plan and changes nothing; on a terminal it asks, and `--yes` applies it. Imports pass the same license and audit gates as `import`; `--allow-risky` takes skills with audit findings |
| `add <name\|@pack>… [dir] [--force] [--dry-run] [--json]` | Copy skills and whole packs into a project, link them, record them in the manifest. A pack member that is not in the library yet is reported as skipped; an explicitly named one fails |
| `add <owner/repo>[@ref] [dir] --skill NAME… [--dry-run] [--allow-risky] [--json]` | Import from GitHub into the library and install into the project in one step. The preview reports `added_tokens` and `budget_after`. Without `--skill`, a multi-skill source lists its skills and exits 2 |
| `remove <name\|@pack>…` | Remove skills or a pack to trash. Project manifest ownership determines which shared or manually added copies stay. For older manifests missing an association, re-add the pack you want to keep before removing the other one. |
| `status [dir] [--agents [--include-global]] [--json]` | State of every project skill. A note marks copies that match the committed manifest while this machine's library differs, and copies that match the library but not the manifest. `--agents` lists on-disk locations for Claude Code, Codex, Cursor, GitHub Copilot CLI and OpenCode. Add `--include-global` to compare with their standard personal skill directories. |
| `doctor [dir] [--json]` | Links, drift, shadowing by global skills, description token budget, packs with missing skills |
| `diff <name> [-C dir]` | Show a unified diff against the library. For a project-only skill, report whether its tree matches the recorded manifest hash |
| `update [names] [--force] [--dry-run] [--json]` | Refresh `outdated` copies. Explicit names can include local edits or pins with `--force`. Use `--dry-run` to preview eligible and blocked updates without writing files. Exit 1 if any selected update is blocked. |
| `update-projects [--dry-run]` | Refresh outdated skills in every registered project |
| `adopt [names] [--project]` | Start tracking copies that were added before the manifest existed. `--project` tracks named folders as project skills, including a library skill that should stop following the library |
| `new <skill> --project [-C dir] -d DESC [--from-file F] [--lang en\|vi]` | Create a skill that lives only in this project: `.agents/skills/<skill>`, its Claude link or copy, and a manifest entry with `"source": "project"`. Other projects never see it in `search` or `recommend`; `verify` checks it like any skill. After editing it, `update <skill>` records the new content |
| `pin <names> [--json]` · `unpin <names> [--json]` | Keep a project copy as it is: skipped by `update`, accepted by `verify` |
| `repair-links [dir] [--json]` | Repair Claude links and copies. When only the project skill has changed, refresh the unchanged Claude copy. Reports separately edited copies and occupied paths for manual review. |
| `repair-links [-C dir] --mode copy\|symlink\|off [--dry-run]` | Preview or change the project's Claude paths and store the mode in its manifest.. `--mode off` is for projects without Claude Code: it removes the `.claude/skills` links and copies skillman made (other entries stay), and later installs add none; every other agent reads `.agents/skills` |
| `export [-C dir] [--format markdown] [--output file] [--force]` | List skill names, short descriptions and project-relative paths. Defaults to stdout. Use `--force` to replace an existing output file. |
| `library duplicates [--json]` | Near-duplicate library skills: names that differ only by generic words or a vendor (`postgres` / `postgres-best-practices`, `react-best-practices` / `vercel-react-best-practices`), or nearly the same description from different sources. Skills from one source are treated as deliberate siblings. `info` lists them under `similar` with their description cost, `doctor` warns when a project has both, and `recommend` shortlists only one of a pair, preferring an installed copy. |
| `doctor --self [--json]` | Checks this installation instead of a project: the running binary and its revision, broken or different `skillman`, `skill-add` and `skill-search` entries on PATH and in `~/.local/bin`, leftovers from the Python version in the library (dangling `scripts` link, old README, outdated `skillman` skill), uncommitted library changes, a read-only state directory and the global agent skill links. Each finding names a fix; exits 1 on errors. |
| `verify [dir] [--json]` | **CI check.** Requires a valid manifest, matching copies and a valid Claude link or mirror. Pinned edits are accepted when the layout is intact. Needs no library. |
| `audit [dir \| skill-dir] [-C dir] [--library] [--fail-on review\|error\|never] [--max-tokens N] [--format text\|json\|sarif] [-q] [--json]` | **Offline risk scan** of every agent skill folder (`.agents`, `.claude`, `.cursor`, `.github`, `.gemini`, …), with a rule, file and line per finding: validation errors, hooks, downloads run by a shell, credential and `.env` reads, hidden Unicode, HTML-comment instructions, image and environment exfiltration, broad `allowed-tools`, symlinks, executables. `--format sarif` writes SARIF 2.1.0 for code scanning; `--max-tokens` fails when descriptions exceed N. A folder without skills passes. See [CI](ci.md) |
| `trust [dir] [--add owner\|owner/repo\|host]… [--remove X]… [--clear] [--json]` | Limit the upstream sources a project installs from, kept as `trust` in the manifest. Installs, previews, `setup`, `import -C` and `add <owner/repo>` refuse other sources; local and project-only skills are always allowed. On other hosts the owner is `host/group` (`gitlab.com/acme`); a website source is its host name (`developers.cloudflare.com`) |
| `agents-md [dir] [--file AGENTS.md] [--check] [--json]` | Write the project's skill list into AGENTS.md between `skillman:skills` markers for agents that read AGENTS.md but not `.agents/skills`; the rest of the file is kept. `--check` exits 1 when the list is out of date |
| `import-lock [skills-lock.json\|agents.lock] [-C dir] [--dry-run] [--allow-risky] [--json]` | Move a project from `npx skills` (`skills-lock.json` v1/v2) or dotagents (`agents.lock`) to skillman: import each pinned skill through the license and audit gates, adopt the existing `.agents/skills` copy or install it. Local sources are skipped |
| `projects [--json]` | Projects where skillman installed skills |

`add --dry-run` reports the requested action and reason for each skill, including blocked paths and
skipped pack members. A computed preview exits 0. Check its `ok` field before applying. `added_tokens`
counts eligible new or restored skills and `budget_after` also accounts for replacements.

### Project skill states

| State | Meaning | What to do |
|---|---|---|
| `ok` | Same content as the library, or matches the recorded hash for a project-only skill | nothing |
| `outdated` | The library has a newer version, the project copy is untouched | `update` |
| `modified` | Edited in the project, the library did not change | keep and `pin`, or `update --force` |
| `conflict` | Edited in the project **and** changed in the library | `diff`, then decide |
| `untracked` | A folder in `.agents/skills` the manifest does not know | `adopt` |
| `missing` | In the manifest, gone from disk | `add <name>` or `update <name> --force` to restore from the library |
| `orphan` | Tracked, but the skill is no longer in the library | keep or `remove` |
| `invalid` | A symlink or file where a real directory should be | fix by hand |

## Packs

| Command | Description |
|---|---|
| `pack list [--vendor] [-v] [--json]` | Packs with resolved sizes (`-v` lists members) |
| `pack show <pack> [--json]` | Members (own and via `extends`), descriptions, token total |
| `pack create <pack> [skills…] [-d DESC] [--extends a,b]` | New pack |
| `pack add <pack> <skills…>` · `pack rm <pack> <skills…>` | Change members |
| `pack describe <pack> <text…>` · `pack extends <pack> [packs…]` | Change description / composites |
| `pack rename <old> <new>` · `pack delete <pack>` | Rename (updates `extends` elsewhere) / delete to trash |

Pack files are written exactly as before (PyYAML style), so editing them causes no noise in the library's git.

## Library commands

| Command | Description |
|---|---|
| `library check [skills…] [--pack P] [--log] [--json]` | Read-only upstream check for all, one pack, or chosen skills |
| `library auto-safe` | Apply only safe updates and commit them; risky ones wait in the queue |
| `library apply [skills…] [--allow-risky] [--no-commit]` | Apply every changed skill you selected |
| `library pending [--json]` | Risky updates waiting for review |
| `library rollback <skill>` | Restore the previous library version from git and pin it |
| `library pin <skills>` · `library unpin <skills>` | Freeze a library skill against upstream updates |
| `library new <skill> [-d DESC] [--from-file F] [--lang en\|vi] [--no-commit]` | Scaffold a local library skill (no upstream; updates never touch it) and commit it with the index. Placeholder descriptions such as `x` are refused; without `-d` a TODO description is written. `--from-file` takes a SKILL.md (its body and description) or a Markdown body; `--lang vi` uses Vietnamese headings. `skillman new <skill>` is the same |
| `library rebuild-index` · `library validate [--strict] [-v]` | Re-validate every skill, rewrite `INDEX.md/json` and `VALIDATION.md` |
| `library build-packs` | Regenerate `packs/vendor/*` (one pack per upstream owner with ≥ 3 skills) |
| `trash list \| restore <id> \| empty --yes [ids] [-C dir]` | Removed project copies and deleted packs. Use `-C dir` to include entries saved in that project's fallback trash. |
| `init` | Create or refresh the library: starter packs, `repos.txt`, the `skillman` skill, `.gitignore`, and Git history. When Git lacks an identity, automated commits use `skillman <skillman@localhost>` for missing identity fields |
| `import <source> [--list] [--skill name] [-C dir] [--dry-run] [--commit SHA \| --digest name=sha256:…] [--allow-risky] [--json]` | Accepts HTTPS repositories on other hosts too (`https://gitlab.com/group/sub/proj`, `.../-/tree/<ref>/<dir>`, GitHub Enterprise `.../tree/<ref>/<dir>`, `host/group/proj@ref`; private ones through Git's credential helper), a GitHub slug (`owner/repo`, `owner/repo@branch`, `@tag` or `@<7+ hex commit>`), repository URL or skill directory URL. `--commit` also takes an abbreviated SHA. Lists choices for multi-skill sources. Repeat `--skill` to select several. The default destination is the library. Add `-C` to install into a project. Dry-run fetches into the cache and returns commit-pinned `apply_args`. A site URL (`https://example.com`) reads its `/.well-known/agent-skills/index.json` (schema 0.2.0): every artifact must match its `sha256:` digest, archives (`.tar.gz`, `.zip`) may not contain `..`, absolute paths or links, and `SOURCE.json` records the index, URL and digest. Dry-run `apply_args` pin each website skill with `--digest name=sha256:…` and the replay is refused if the index lists another digest. Such skills have no Git upstream, so `library check` lists them as `no-upstream`. |
| `bootstrap --pack core\|web-vue\|postgres [--dry-run] [--allow-risky] [--json]` | Preview pinned sources offline or import missing starter members into the library and commit them with the rebuilt index. Existing skills and upstream candidate selections are preserved. After inspecting audit findings, `--allow-risky` accepts review-level findings. Validation errors and missing licenses still block import. |
| `agent-setup [--dry-run] [--remove] [--no-claude] [--no-codex]` | Install the bundled `skillman` skill in `~/.claude/skills` and `~/.agents/skills` using links on Linux/macOS and managed copies by default on Windows |

## Import pipeline

| Command | Description |
|---|---|
| `upstream verify [repos.txt] [-j 8] [--catalog FILE]` | Sparse, blob-less clone of each repo in `staging/repos.txt`. Refreshes `staging/CANDIDATES.md` and keeps selections at the same commit and folder. `--catalog` also writes the results in the catalog format that ships in the binary (`staging/catalog.json`). |
| `upstream candidates [words] [--ticked] [--new] [--json]` | List candidates with their line numbers |
| `upstream tick --pack core web-vue` | Tick the candidates a pack needs (one per name, licensed repos first) |
| `upstream tick --tier official --max-per-repo 40` · `--repo owner/name` · `--reset` | Tick in bulk |
| `upstream tick --line N … [--untick]` | Tick or untick specific candidates |
| `upstream import [--dry-run] [--update] [--rename-collisions] [--allow-risky]` | Import ticked candidates at the verified commit, audit their files and rebuild the index. Review-level findings require `--allow-risky`. A preview may use the cache. The library skills and import log are written on apply. |

## Compatibility aliases

`install` → `add`, `uninstall` → `remove`, `packs` → `pack list`, `expand <packs>`, `validate-packs`,
`update-library --check|--apply|--auto-safe [--pack P]`, `rebuild-index`, `rollback`, `lib-pin`, `lib-unpin`,
`new` → `library new`.

## TUI keys

Global: `1`–`9` or `[` `]` switch tabs · `tab`/`shift+tab` move between panes · `/` search or filter ·
`↑↓ j k PgUp PgDn g G` move · `space` select · `ctrl+a` select all shown · `esc` clear · `enter` open ·
`ctrl+p` command palette · `ctrl+g` import from GitHub · `?` help · `ctrl+r` reload · `q` quit.

Mouse: click a tab, a row, the ● column (select) or a footer key; double-click a row to open it; the wheel scrolls
the pane under the pointer; drag the `│` divider in Library to resize the preview; click outside a dialog to close it.

| Tab | Keys |
|---|---|
| 1 Library | `i` install selection · `x` remove from project · `p` add to pack (or a new pack) · `enter` full SKILL.md · `w` warnings |
| 2 Browse | `enter`/`→` expand · `←` collapse · `i` install selection · `I` install the stack's pack · `n` new pack from selection (or everything shown) · `p` add to pack · `u` only not installed · `/` filter the group |
| 3 Packs | `i` install · `u` remove from project · `n` new · `a`/`x` add/remove skill · `e` description · `E` extends · `r` rename · `d` delete · `v` vendor packs |
| 4 Project | `S` set up project · `u`/`U` update one/all · `D` diff · `x` remove · `P` remove pack · `a` adopt · `t` pin · `s` suggest · `o` doctor · `v` verify · `A` audit · `l` fix links · `c` change project |
| 5 Updates | `c` check all · `K` check a pack · `L` check the Library selection · `enter` changelog + diff · `a` apply selected · `A` apply all safe · `r` rollback · `f` only changes · `p` update projects |
| 6 Upstream | `space` tick · `I` preview import (Enter to continue to confirmation) · `t` only ticked · `V` verify repos · `/` filter |
| 7 Validation | `/` filter · `enter` open in Library · `v` re-validate |
| 8 Trash | `R` restore · `D` diff vs library · `x` delete forever · `E` empty |
| 9 Settings | `↑↓` choose a preference · `enter` edit, toggle, or preview the change |

Skillman saves the interface language in `settings.json` under `SKILLMAN_STATE` (`~/.local/state/skillman` by default). A fresh installation uses English.
