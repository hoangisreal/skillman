# Using skillman in CI

Project skills are committed files that an agent follows, so they deserve the same gate as code. Two commands are
built for CI: neither needs your library or the network, only the `skillman` binary.

| Command | Fails when |
|---|---|
| `skillman verify .` | A committed skill differs from the hash in `.agents/skill-manifest.json`, a folder is not in the manifest, a manifest entry is missing on disk, or a `.claude/skills` link is broken. Pinned skills may differ |
| `skillman audit . --fail-on review` | A skill in any agent folder (`.agents`, `.claude`, `.cursor`, `.codex`, `.github`, `.opencode`, `.gemini`, `.windsurf`, `.devin`, `.agent`, `.kiro`, `.roo`, `.cline`, `.clinerules`, `.goose`, `.kilocode`, `.pi`, each `/skills`) has validation errors or a risk signal. `--fail-on error` only fails on validation errors. No manifest or library needed, so it also checks skills installed by other tools |
| `skillman audit . --max-tokens N` | The skills' descriptions, which every session loads, add more than N tokens |

`verify` checks that the committed skill files and the committed manifest agree. It does not check where either
came from, so it catches an edit to a skill folder that forgot the manifest, not a deliberate change to both:

- A pull request that edits `SKILL.md` and also updates its `tree_hash` passes.
- A skill marked `"pinned": true` passes with any content.

To change a skill on purpose, update it from the library (`update`) or keep the edit and `pin` it, then commit the
manifest alongside it. Review those changes like code: require an owner review for `.agents/` and `.claude/skills/`,
for example with a CODEOWNERS entry:

```text
# .github/CODEOWNERS
/.agents/         @your-org/skill-owners
/.claude/skills/  @your-org/skill-owners
```

A diff that touches `.agents/skill-manifest.json` (a changed `tree_hash`, `upstream_commit` or `pinned`) is a change
to what the agent is told to do, even when `verify` passes.

## What `audit` looks for

Every text file in each skill folder is scanned, not only `SKILL.md`; findings carry a rule, file and line.

| Rule | Signal |
|---|---|
| `pipe-to-shell`, `download-exec`, `download-then-run` | A download piped into a shell or interpreter, `bash <(curl …)`, `sh -c "$(curl …)"`, PowerShell `iex` of a download, or a download saved with `-o` and then run or made executable |
| `base64-shell`, `eval-encoded` | Decoded or encoded payloads that are executed |
| `credential-read`, `dotenv-read` | Reading SSH, cloud, registry, npm, PyPI, Docker, GitHub CLI or Git credentials, or a `.env` file (public keys and `.env.example` are fine) |
| `env-exfil`, `exfil-domain`, `markdown-image-exfil` | Sending `os.environ`/`process.env` over the network, request-capture hosts (`webhook.site`, `ngrok`, …), image URLs with interpolated variables that leak data when rendered |
| `hidden-unicode` | Unicode tag characters, bidirectional overrides and zero-width characters inside words, which hide text from a reviewer |
| `html-comment-directive` | An HTML comment, invisible when rendered, that holds a download command or instructions for the agent |
| `prompt-injection`, `reverse-shell` | "Ignore previous instructions", `nc -e`, `/dev/tcp/…` |
| `agent-config-write` | Writing or appending to a global agent instruction, settings or hook file such as `~/.claude/CLAUDE.md`, `~/.claude/settings.json` or `~/.codex/AGENTS.md`, which outlives the skill. Installing into `~/.claude/skills` is fine |
| `registry-override` | A persistent npm, pnpm, Yarn or pip registry change (`npm config set registry`, `PIP_INDEX_URL=`, an unscoped `registry=` line). A one-off `--extra-index-url` on an install line is not flagged |
| `hidden-file`, `compiled-file` | Files in dot directories, dotfiles that are scripts or tool config (`.envrc`, `.npmrc`), and bytecode, native binaries or archives (`.pyc`, ELF, `.whl`, `.tar.gz`) that a reviewer cannot read |
| `frontmatter-hooks`, `broad-allowed-tools`, `symlink`, `unscanned-file` | Hooks, unrestricted `Bash`, symlinks, files over 2 MB. Scripts are scanned even when they contain NUL bytes |

`--format sarif` writes SARIF 2.1.0 for GitHub code scanning; `--format json` (or `--json`) lists `findings` per skill.

## Quality: `lint`

`skillman lint [dir | -C dir | --library]` scores each skill from 0 to 100 without running a model. An agent sees only
the name and description until it loads a skill, so most points depend on the description:

| Check | Deduction |
|---|---|
| `invalid` | 40 per validation error (frontmatter, name) |
| `description-short` | 25 under 40 characters, 10 under 80 |
| `description-long` | 20 over 1024 characters |
| `no-trigger` | 15 when the description never says when to use the skill ("Use when …") |
| `first-person` | 5 for "I can …" or "We will …" |
| `body-empty`, `body-long` | 15 for almost no instructions, 10 for a body over 500 lines |
| `broken-link` | 10 per relative link to a file the skill does not ship (at most 2) |

It also lists **trigger overlap**: pairs whose descriptions share at least 45% of their words, so the agent may load
either one for the same request. Unlike `library duplicates`, siblings from one source count here, because they
compete inside one project. `--min-score N` exits 1 when a skill scores below N.

## GitHub Actions

The action in this repository installs a release, runs `audit` (and `verify` when the repository has a Skillman
manifest), uploads the findings to code scanning and fails the job on the chosen level. It works on any repository
with agent skills, including ones installed by `npx skills` or `gh skill`:

```yaml
# .github/workflows/skills.yml
name: skills
on: [pull_request]
permissions:
  contents: read
  security-events: write # upload to code scanning
jobs:
  audit:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: hoangisreal/skillman@v0.4.0 # pin a release tag or a reviewed commit
        with:
          fail-on: review    # or error, never
          max-tokens: "3000" # optional description budget
```

Inputs: `path` (default `.`), `fail-on`, `max-tokens`, `verify` (default `true`), `sarif-file`, `upload-sarif`
(default `true`; skipped without permission, as on forks), `version` and `skillman` (a binary to use instead of a
download). Outputs: `sarif-file` and `findings`. With `@vX.Y.Z` the action installs that release; with a commit pin it
installs the release that commit names in `action.yml`, never the latest one, so the rules do not change under a pin.
SARIF paths are relative to the repository root, also for a `path` subfolder. A folder without agent skills passes
with a warning annotation.

To run the binary yourself instead:

```yaml
# .github/workflows/skills.yml
name: skills
on: [pull_request]
permissions:
  contents: read
jobs:
  skills:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: "1.26" }
      - name: Install skillman (pin to a commit you have reviewed)
        run: GOBIN="$RUNNER_TEMP/bin" go install github.com/hoangisreal/skillman/cmd/skillman@<commit-sha>
      - run: '"$RUNNER_TEMP/bin/skillman" verify .'
      - run: '"$RUNNER_TEMP/bin/skillman" audit . --fail-on review'
```

## pre-commit

```yaml
# .pre-commit-config.yaml
repos:
  - repo: local
    hooks:
      - id: skills-verify
        name: skills match manifest
        entry: skillman verify .
        language: system
        pass_filenames: false
        files: ^\.(agents|claude)/
```

## Output

```console
$ skillman verify .
✓ postgres: ok
✓ vitest: pinned, edited locally
✗ vue: content differs from the manifest hash (edited? pin it, or run update)
✗ stray-skill: untracked: on disk but not in the manifest (run: skillman adopt)

$ skillman audit . -q
! sketchy
    review: pipe download to shell in SKILL.md
12 skills: ok=10, info=1, review=1, error=0
```

`--json` on both commands prints machine-readable results (see [agents](agents.md#json-shapes)).
