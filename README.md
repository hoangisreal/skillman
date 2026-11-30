# Skillman

**Pick, audit and install agent skills per project, then keep them in sync.**

Skillman is one offline Go binary with a CLI and a terminal UI. It finds the skills that fit a project, checks them for
prompt-injection and exfiltration patterns before they reach your agent, installs reviewable copies in
`.agents/skills/`, and verifies them in CI. It sends no telemetry.

[Install](#install) · [Quickstart](#quickstart) · [Add skills from GitHub](#add-skills-from-github) · [Audit any repository](#audit-any-repository) · [Terminal UI](#terminal-ui) · [Coding agents](#use-with-coding-agents) · [Teams](#teams-and-ci) · [Documentation](#documentation)

![Skillman Library filtered to Vue skills, with an installed skill and its Markdown preview](docs/screenshots/1-library.png)

- **One step from a new project to installed skills.** `skillman setup` detects the stack, takes the matching packs,
  fetches missing skills from pinned upstream commits and installs them, after showing you the plan.
- **A security gate, not just a downloader.** Every import is audited: hidden Unicode, instructions in HTML comments,
  image and environment exfiltration, downloads run by a shell, credential reads, hooks. `skillman audit` checks any
  repository's skills, whichever tool installed them, and reports to GitHub code scanning.
- **A token budget.** Every skill description is loaded into every session. Skillman shows what each install adds and
  warns before the budget is exceeded.
- **Reviewable, verifiable copies.** Skills are committed files with a manifest of content hashes. Pull requests show
  every changed line an agent will read, teammates and cloud agents get them with a checkout, and `skillman verify`
  fails CI on drift.
- **Works with the agents you use.** Codex, Cursor, GitHub Copilot, Gemini CLI, OpenCode, Antigravity, Amp, Windsurf,
  Roo Code and Goose read `.agents/skills/`; Claude Code gets a link or copy in `.claude/skills/`.

## Install

Skillman needs **Git** for imports and library history. The installers download the latest release for your system,
check it against the release's `SHA256SUMS`, and stop on a mismatch.

On Linux or macOS, the binary goes to `~/.local/bin` with the `skill-add` and `skill-search` shortcuts:

```sh
curl -fsSL https://raw.githubusercontent.com/hoangisreal/skillman/main/get.sh | sh
skillman --version
```

In Windows PowerShell, the binary goes to `%LOCALAPPDATA%\Programs\skillman`:

```powershell
irm https://raw.githubusercontent.com/hoangisreal/skillman/main/get.ps1 | iex
skillman --version
```

Set `SKILLMAN_VERSION=v0.4.0` to pin a release and `BIN_DIR` to choose the directory.

<details>
<summary>Build with Go, install from a clone, or download an archive</summary>

With **Go 1.26+**:

```sh
go install github.com/hoangisreal/skillman/cmd/skillman@main
```

If your shell cannot find `skillman`, add `go env GOBIN` (or the `bin` directory inside `go env GOPATH`) to your
`PATH`. From a clone on Linux or macOS, `./install.sh --no-global-skill` builds into `~/.local/bin` and initializes the
library.

[Releases](https://github.com/hoangisreal/skillman/releases) have archives for Linux, macOS and Windows on `amd64` and
`arm64`, with a `SHA256SUMS` file. Check your archive with `sha256sum` (Linux), `shasum -a 256` (macOS) or
`Get-FileHash -Algorithm SHA256` (PowerShell), extract it and put the executable on your `PATH`.

</details>

## Quickstart

From a project directory (or pass `-C <dir>`), preview the setup. Nothing changes yet:

```sh
skillman setup
```

```text
@core (baseline)
  tdd                                import         ≈46t  mattpocock/skills@abeeaf95660b
  verification-before-completion     import         ≈70t  obra/superpowers@8ca22dba9a94
  …
@web-react (package.json)
  shadcn                             import         ≈64t  shadcn-ui/ui@0e5b2e621a9e
  vite                               import         ≈55t  antfu/skills@4a6bb39e7b45
  vitest                             import         ≈53t  antfu/skills@4a6bb39e7b45
  …
@web-quality (package.json)
  accessibility                      import         ≈64t  addyosmani/web-quality-skills@afa8da942115
  …
12 to import, 0 from the library, 0 already installed, 0 unavailable
≈665 added description tokens → 1055/2000
```

Each skill shows where it comes from (a pinned commit from a curated list of 104 repositories that ships with
Skillman) and the description tokens it adds. Skills without a licensed source are marked `unavailable`. Apply the
plan (this one fetches from nine repositories in about a minute), then check the result:

```sh
skillman setup --yes
skillman verify .
```

The first command that needs it creates your library in `~/skill-library`. Imports pass the license and audit gates;
a skill with audit findings is reported and left out unless you review it and pass `--allow-risky`. Use
`--pack <name>` to set up fewer packs, and `skillman recommend --task "<words>"` for skills that fit a specific task.

Commit `.agents/skills/`, `.agents/skill-manifest.json` and `.claude/skills/` (with the generated `.gitattributes`).
Keep `.agents/.skillman.lock` in `.gitignore`.

## Add skills from GitHub

Preview a skill from any repository, with its license, audit level and token cost, then install it:

```sh
skillman add vuejs-ai/skills --skill vue-testing-best-practices --dry-run
skillman add vuejs-ai/skills --skill vue-testing-best-practices
```

`add` imports into your library and installs into the project in one step. Pin a version with `owner/repo@v1.2.0`,
`@main` or an abbreviated commit (`@1a2b3c4`). List a repository's skills with `skillman import <source> --list`.
HTTPS repositories on other hosts work the same way: `https://gitlab.com/group/project`, a GitLab
`/-/tree/<ref>/<dir>` URL, or GitHub Enterprise; private ones use Git's credential helper.

Sites that publish skills at `/.well-known/agent-skills/` ([discovery RFC v0.2.0](https://github.com/cloudflare/agent-skills-discovery-rfc))
work too: `skillman import https://developers.cloudflare.com --list`, then `skillman add https://developers.cloudflare.com --skill wrangler`.
Each artifact is checked against the index's SHA-256 digest before it is unpacked, archives may not escape the skill
folder, and the same audit applies. Allow such a site in a project with `skillman trust --add developers.cloudflare.com`.

Skills in your library install by name: `skillman add tdd`, or a whole pack with `skillman add @core`.
`skillman search "vue testing"` and `skillman info tdd --body` inspect them first.

## Audit any repository

`skillman audit` scans every agent skill folder in a repository (`.agents`, `.claude`, `.cursor`, `.github`,
`.gemini`, `.windsurf`, `.kiro`, `.roo`, …), with no manifest or library, so it also checks skills installed by
`npx skills`, `gh skill` or by hand:

```sh
skillman audit .
skillman audit . --format sarif > skills.sarif
skillman audit . --max-tokens 3000
```

Each finding has a rule, file and line. It exits non-zero on `review` findings (`--fail-on error` for errors only).
In GitHub Actions, the action in this repository runs the audit, uploads the findings to code scanning, verifies the
Skillman manifest when there is one and fails the job:

```yaml
permissions:
  contents: read
  security-events: write
steps:
  - uses: actions/checkout@v4
  - uses: hoangisreal/skillman@v0.4.0
    with:
      fail-on: review
      max-tokens: "3000"
```

[What the audit looks for and CI options](docs/ci.md)

## Terminal UI

Run `skillman` in your project. Press `/` to search, `Space` to select and `i` to preview the installation; `2`
browses by stack and `4` opens the project. In the Project tab, `S` sets up the project and `s` suggests skills for a
task. `Ctrl+G` imports from GitHub, `Ctrl+P` opens every command, and `?` lists the keys of the current tab.

![Install confirmation showing the selected Vue Router skill, both destination paths, and its description token cost](docs/screenshots/8-install-preview.png)

Press `9` for **Settings**: the language (**English** or **Tiếng Việt**), the description token budget, mouse capture
and the Claude installation mode. [All screenshots](docs/screenshots) · [Keyboard shortcuts](docs/commands.md#tui-keys)

## Use with coding agents

| Agent | Reads |
| --- | --- |
| Codex, Cursor, GitHub Copilot, Gemini CLI, OpenCode, Antigravity, Amp, Goose | `.agents/skills/` |
| Windsurf, Roo Code | `.agents/skills/` (and their own folders) |
| Claude Code, Cline | `.claude/skills/` (a link to or a copy of `.agents/skills/`) |

`skillman status --agents` shows what each agent sees in the project, with duplicates; add `--include-global` for
personal folders. A project without Claude Code can drop the `.claude/skills/` entries with
`skillman repair-links --mode off`. For agents that read `AGENTS.md` but no skills folder, `skillman agents-md` writes
the skill list there (`--check` keeps it current in CI).

To teach agents to use Skillman itself, run `skillman agent-setup` once, or `skillman add skillman` in one project,
then ask:

> Set up this project's skills with Skillman. Show me the plan and the added description tokens before installing.

[Agent setup and JSON output](docs/agents.md)

## Teams and CI

- **Verify.** `skillman verify .` fails when a committed skill differs from the manifest, a folder is missing from it,
  or a Claude link is broken. It needs only the binary. [CI examples](docs/ci.md)
- **Trust.** `skillman trust --add anthropics --add acme/skills` limits the upstream sources the project installs
  from; installs, `setup` and imports refuse others. The policy lives in the manifest, so it is reviewed like code.
- **Update.** `skillman library check` shows upstream changes; `skillman library auto-safe` applies only those whose
  audit finds nothing new; `skillman update` copies reviewed versions into a project. [Updates and rollback](docs/updates.md)
- **Windows.** New Windows projects use copies instead of symlinks. Convert an existing project with
  `skillman repair-links --mode copy --dry-run`, then without `--dry-run`, and commit the result.

### Moving from npx skills or dotagents

`skillman import-lock` reads `skills-lock.json` (`npx skills`) or `agents.lock` (dotagents), imports each pinned skill
through the same license and audit gates, and adopts the copies already in `.agents/skills/`:

```sh
skillman import-lock --dry-run
skillman import-lock
```

## Daily commands

| Task | Command |
| --- | --- |
| Set up or extend a project | `skillman setup`, `skillman add <name\|@pack\|owner/repo>` |
| Find a skill for a task | `skillman recommend --task "postgres migration" --brief` |
| Check the project and its token budget | `skillman status`, `skillman doctor` |
| Refresh project copies | `skillman update --dry-run`, then `skillman update` |
| Remove or recover a skill | `skillman remove tdd`, `skillman trash list -C .`, `skillman trash restore <id> -C .` |
| Check upstream changes | `skillman library check`, `skillman library auto-safe` |
| Gate a pull request | `skillman verify .`, `skillman audit . --fail-on review` |

`skillman --help` groups every command by task; `skillman help <command>` shows its options.

## Configuration

| Environment variable | Default | Controls |
| --- | --- | --- |
| `SKILL_LIBRARY` | `~/skill-library` | Local skills, packs and upstream sources |
| `SKILLMAN_STATE` | `~/.local/state/skillman` | Project registry, trash and personal settings |
| `SKILL_TOKEN_BUDGET` | `2000` unless set in Settings | Description token budget for the CLI and TUI |

## Documentation

- [Commands and keyboard shortcuts](docs/commands.md)
- [Verify and audit skills in CI](docs/ci.md)
- [Agent setup and automation](docs/agents.md)
- [Create and combine skill packs](docs/packs.md)
- [Customize domains and stacks](docs/taxonomy.md)
- [Review upstream updates and roll back](docs/updates.md)
- [Architecture and on-disk formats](docs/architecture.md)
- [Recommendation evaluation and benchmarks](docs/selection-evaluation.md)

<details>
<summary>Upgrade from Skillman 0.1 (Python)</summary>

Run `./install.sh` again. The Go version reads your existing library, packs, manifests, trash and registry. Replace
`python3 ~/skill-library/scripts/skillcore.py <command>` with `skillman <command>`. The legacy `skill-add` and
`skill-search` shortcuts keep their syntax.

</details>

## Contributing and license

See the [contributing guide](CONTRIBUTING.md) for local setup and tests. Skillman is [MIT licensed](LICENSE). Imported
skills keep their upstream licenses and provenance.
