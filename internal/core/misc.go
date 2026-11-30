package core

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/pmezard/go-difflib/difflib"
)

// ── diff ──

func splitKeepEnds(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.SplitAfter(s, "\n")
	if parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// ProjectDiff compares against the source available for this skill. A
// project-only manifest records a tree hash, so it can report drift only.
func ProjectDiff(project string, s SkillStatus) string {
	if s.State == "invalid" || (s.Scope == ProjectSource && s.State == "missing") {
		return "Project skill is " + s.State + "."
	}
	if s.Scope == ProjectSource {
		if s.MatchesManifest != nil && *s.MatchesManifest {
			return "The project skill matches its recorded manifest hash."
		}
		return "The project skill differs from its recorded manifest hash. Run skillman update to record the edit."
	}
	if !s.InLibrary {
		return "No library version is available for comparison."
	}
	return DiffText(filepath.Join(SKILLS, s.Name), Dest(project, s.Name), "library", "project", 0)
}

// DiffText is a unified diff of two skill dirs (Python diff_text).
func DiffText(a, b, labelA, labelB string, maxLines int) string {
	if maxLines <= 0 {
		maxLines = 4000
	}
	files := map[string]bool{}
	for _, base := range []string{a, b} {
		if !IsDir(base) {
			continue
		}
		for _, e := range Rglob(base) {
			if e.IsFile() && !hasIgnoredPart(e.Rel, HashIgnore) {
				files[e.Rel] = true
			}
		}
	}
	rels := make([]string, 0, len(files))
	for f := range files {
		rels = append(rels, f)
	}
	sort.Strings(rels)
	var out strings.Builder
	n := 0
	for _, rel := range rels {
		fa, fb := filepath.Join(a, rel), filepath.Join(b, rel)
		var la, lb []string
		if Exists(fa) {
			t, err := ReadText(fa)
			if err != nil {
				continue
			}
			la = splitKeepEnds(t)
		}
		if Exists(fb) {
			t, err := ReadText(fb)
			if err != nil {
				continue
			}
			lb = splitKeepEnds(t)
		}
		if strings.Join(la, "") == strings.Join(lb, "") {
			continue
		}
		s, _ := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{A: la, B: lb, FromFile: labelA + "/" + rel,
			ToFile: labelB + "/" + rel, Context: 3, Eol: "\n"})
		out.WriteString(s)
		n += strings.Count(s, "\n")
		if n > maxLines {
			out.WriteString("\n… (diff truncated)\n")
			break
		}
	}
	if out.Len() == 0 {
		return "(no differences)\n"
	}
	return out.String()
}

// ── stack detection ──

type SuggestRule struct {
	Pack  string
	Globs []string
	Rx    *regexp.Regexp // nil = file presence is enough
}

func rx(s string) *regexp.Regexp { return regexp.MustCompile(s) }

var SuggestRules = []SuggestRule{
	{"web-vue", []string{"package.json"}, rx(`"(vue|nuxt|@nuxt/[^"]+|pinia|vitepress)"\s*:`)},
	{"web-react", []string{"package.json"}, rx(`"(react|next|react-dom)"\s*:`)},
	{"web-svelte", []string{"package.json"}, rx(`"(svelte|@sveltejs/kit)"\s*:`)},
	{"nextjs", []string{"package.json"}, rx(`"next"\s*:`)},
	{"auth", []string{"package.json", "pyproject.toml", "requirements*.txt"}, rx(`"(@auth0/[^"]+|next-auth|@auth/core|auth0)"\s*:|(?m)^\s*"?auth0(-python)?\b`)},
	{"payments", []string{"package.json", "pyproject.toml", "requirements*.txt", "Gemfile", "go.mod"}, rx(`"(stripe|@stripe/[^"]+)"\s*:|(?m)^\s*"?stripe\b|gem ["']stripe["']|github\.com/stripe/stripe-go`)},
	{"mobile-rn", []string{"package.json", "app.json"}, rx(`"(expo|react-native)"`)},
	{"node-backend", []string{"package.json"}, rx(`"(@nestjs/core|hono|express|fastify|prisma|@prisma/client|@apollo/server|graphql)"\s*:`)},
	{"cloudflare", []string{"wrangler.toml", "wrangler.json", "wrangler.jsonc"}, nil},
	{"python", []string{"pyproject.toml", "requirements*.txt", "setup.py", "uv.lock"}, nil},
	{"ml-train", []string{"pyproject.toml", "requirements*.txt"}, rx(`\b(torch|transformers|trl|peft|unsloth|ultralytics|wandb|mlflow|datasets|accelerate)\b`)},
	{"ml-serve", []string{"pyproject.toml", "requirements*.txt", "Dockerfile"}, rx(`\b(vllm|bentoml|tritonserver|onnxruntime)\b`)},
	{"llm-apps", []string{"pyproject.toml", "requirements*.txt", "package.json"}, rx(`\b(langchain|langgraph|langsmith|llama[-_]index|llama_parse|anthropic|openai|qdrant|pymilvus|@anthropic-ai/sdk)\b`)},
	{"data-eng", []string{"pyproject.toml", "requirements*.txt", "dbt_project.yml", "dagster.yaml"}, rx(`(?m)\b(dbt|dagster|apache-airflow|airflow|polars|duckdb|pyspark|kafka|confluent|clickhouse)\b|^name:`)},
	{"postgres", []string{"pyproject.toml", "requirements*.txt", "package.json", "docker-compose*.yml", "compose*.yml", "schema.prisma"}, rx(`\b(psycopg|asyncpg|postgres|postgresql|pg|timescale|supabase|neon)\b`)},
	{"nosql", []string{"pyproject.toml", "requirements*.txt", "package.json", "docker-compose*.yml", "compose*.yml"}, rx(`\b(redis|ioredis|mongodb|mongoose|pymongo|neo4j)\b`)},
	{"jvm", []string{"pom.xml", "build.gradle", "build.gradle.kts", "settings.gradle.kts"}, nil},
	{"dotnet", []string{"*.csproj", "*.sln", "*.fsproj", "global.json"}, nil},
	{"flutter", []string{"pubspec.yaml"}, nil},
	{"docker", []string{"Dockerfile", "*.dockerfile", "docker-compose*.yml", "compose*.yml", "compose*.yaml"}, nil},
	{"iac", []string{"*.tf", "Pulumi.yaml", "*.pkr.hcl"}, nil},
	{"k8s-gitops", []string{"Chart.yaml", "kustomization.yaml", "kustomization.yml"}, nil},
	{"ci-github", []string{".github/workflows/*.yml", ".github/workflows/*.yaml"}, nil},
	{"web3", []string{"foundry.toml", "hardhat.config.*", "Scarb.toml", "Anchor.toml", "Move.toml"}, nil},
	{"qt", []string{"CMakeLists.txt", "*.pro", "*.qml"}, rx(`(?i)\bqt[56]?\b|find_package\(Qt|import Qt`)},
	{"research-writing", []string{"*.tex", "*.bib"}, nil},
}

// StackRules detect languages that have a taxonomy stack but no curated pack.
// Their recommendations come from library skills classified under the stack.
var StackRules = []struct {
	Stack string
	Globs []string
}{
	{"go", []string{"go.mod"}},
	{"rust", []string{"Cargo.toml"}},
	{"php", []string{"composer.json"}},
	{"ruby", []string{"Gemfile", "*.gemspec"}},
	{"ios", []string{"Package.swift"}},
}

var skipScan = set("node_modules", ".git", ".claude", ".agents", ".codex", ".opencode", ".venv", "venv", "dist", "build", "target", ".next", ".nuxt", "__pycache__")

// scanFiles walks d to depth 3 (plus .github/workflows), skipping vendored dirs. Returns relative paths.
func scanFiles(d string) []string {
	var out []string
	filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(d, p)
		if e.IsDir() {
			if p == d {
				return nil
			}
			parent := filepath.Dir(rel)
			depth := 0
			if parent != "." {
				depth = len(relParts(parent))
			}
			if skipScan[e.Name()] || (depth >= 3 && e.Name() != "workflows") {
				return filepath.SkipDir
			}
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	return out
}

// pathMatch = pathlib PurePath.match for relative patterns (matched from the right).
func pathMatch(rel, pattern string) bool {
	pp, pat := relParts(rel), relParts(pattern)
	if len(pat) > len(pp) {
		return false
	}
	off := len(pp) - len(pat)
	for i, g := range pat {
		if ok, _ := filepath.Match(g, pp[off+i]); !ok {
			return false
		}
	}
	return true
}

func anyGlob(rel string, globs []string) bool {
	for _, g := range globs {
		if pathMatch(rel, g) {
			return true
		}
	}
	return false
}

// Suggestion is a pack proposed for a project and the file that triggered it.
type Suggestion struct {
	Pack   string `json:"pack"`
	Reason string `json:"reason"`
	Stack  string `json:"stack,omitempty"` // a detected stack without a curated pack
}

// SuggestPacks proposes library packs from the project's manifests.
func SuggestPacks(d string) []Suggestion {
	signals := ProjectSignals(d)
	packs := signals[:0]
	for _, s := range signals {
		if s.Pack != "" {
			packs = append(packs, s)
		}
	}
	return packs
}

func ProjectSignals(d string) []Suggestion {
	available := map[string]bool{}
	for _, p := range ListPacks() {
		available[p] = true
	}
	return projectSignals(d, available)
}

func projectSignals(d string, available map[string]bool) []Suggestion {
	files := scanFiles(d)
	var out []Suggestion
	if available["core"] {
		out = append(out, Suggestion{Pack: "core", Reason: "baseline"})
	}
	for _, r := range SuggestRules {
		if !available[r.Pack] {
			continue
		}
		for _, f := range files {
			if !anyGlob(f, r.Globs) {
				continue
			}
			if r.Rx == nil {
				out = append(out, Suggestion{Pack: r.Pack, Reason: f})
				break
			}
			st, err := os.Stat(filepath.Join(d, f))
			if err != nil || st.Size() >= 2_000_000 {
				continue
			}
			b, err := os.ReadFile(filepath.Join(d, f))
			if err == nil && r.Rx.Match(b) {
				out = append(out, Suggestion{Pack: r.Pack, Reason: f})
				break
			}
		}
	}
	for _, s := range out {
		if (s.Pack == "web-vue" || s.Pack == "web-react" || s.Pack == "web-svelte") && available["web-quality"] {
			out = append(out, Suggestion{Pack: "web-quality", Reason: s.Reason})
			break
		}
	}
	seen := map[string]int{}
	var dd []Suggestion
	for _, s := range out {
		if i, ok := seen[s.Pack]; ok {
			dd[i] = s
			continue
		}
		seen[s.Pack] = len(dd)
		dd = append(dd, s)
	}
	for _, r := range StackRules {
		for _, file := range files {
			if anyGlob(file, r.Globs) {
				dd = append(dd, Suggestion{Stack: r.Stack, Reason: file})
				break
			}
		}
	}
	return dd
}

// ── audit ──

var AuditLevels = []string{"ok", "info", "review", "error"}

func levelIndex(l string) int {
	for i, x := range AuditLevels {
		if x == l {
			return i
		}
	}
	return -1
}

type AuditReport struct {
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Level       string   `json:"level"`
	Errors      []string `json:"errors"`
	Review      []string `json:"review"`
	Executables []string `json:"executables"`
	// Findings locate every error, review signal and executable (for SARIF).
	Findings []AuditFinding `json:"findings"`
	Tokens   int            `json:"tokens"` // description tokens the skill adds to every session
}

// AuditFinding is one located audit result. Level is error, review or info.
type AuditFinding struct {
	Rule    string `json:"rule"`
	Level   string `json:"level"`
	File    string `json:"file"` // relative to the skill folder, slash-separated
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

// textExt are files an agent may read as text, so one too large to scan needs review.
var textExt = set(".md", ".markdown", ".txt", ".json", ".yaml", ".yml", ".toml", ".html", ".htm", ".xml", ".csv", ".mdx")

// auditTarget is a folder to scan and the skill name agents load it under.
type auditTarget struct{ path, name string }

func auditTargets(target string, library bool) ([]auditTarget, error) {
	if library {
		if !IsDir(SKILLS) {
			return nil, errf("no library skills dir at %s", SKILLS)
		}
		var out []auditTarget
		for _, e := range SortedDir(SKILLS) {
			p := filepath.Join(SKILLS, e.Name())
			if IsDir(p) && !strings.HasPrefix(e.Name(), ".") {
				out = append(out, auditTarget{p, e.Name()})
			}
		}
		return out, nil
	}
	t := expand(target)
	if md := filepath.Join(t, "SKILL.md"); IsFile(md) && !IsSymlink(md) {
		return []auditTarget{{t, filepath.Base(t)}}, nil
	}
	if !IsDir(t) {
		return nil, errf("%s: not a directory", t)
	}
	var out []auditTarget
	scanned := map[string]bool{} // resolved skill folders, so a link to one is not reported twice
	for _, rel := range AgentSkillRoots {
		sk := filepath.Join(t, filepath.FromSlash(rel))
		if !IsDir(sk) {
			continue
		}
		if real, err := filepath.EvalSymlinks(sk); err != nil || !insideDir(real, t) {
			// The skills folder itself leads out of the project: report the link, read nothing.
			out = append(out, auditTarget{sk, rel})
			continue
		}
		for _, e := range SortedDir(sk) {
			p := filepath.Join(sk, e.Name())
			if strings.HasPrefix(e.Name(), ".") || !(IsDir(p) || IsSymlink(p)) {
				continue
			}
			real, err := filepath.EvalSymlinks(p)
			if err == nil && scanned[pathKey(real)] {
				continue // e.g. .claude/skills/x -> ../../.agents/skills/x, already scanned
			}
			if err == nil && IsSymlink(p) && insideDir(real, t) && IsFile(filepath.Join(real, "SKILL.md")) && !IsSymlink(real) {
				// A link to a skill folder elsewhere in the project: scan that folder once,
				// under the link's name, which is the name agents load.
				scanned[pathKey(real)] = true
				out = append(out, auditTarget{real, e.Name()})
				continue
			}
			if err == nil {
				scanned[pathKey(real)] = true
			}
			out = append(out, auditTarget{p, e.Name()})
		}
	}
	return out, nil
}

// AgentSkillRoots are the project folders where coding agents look for skills
// (their documentation as of 2026-11; most also read .agents/skills).
var AgentSkillRoots = []string{".agents/skills", ".claude/skills", ".cursor/skills", ".codex/skills", ".github/skills",
	".opencode/skills", ".gemini/skills", ".windsurf/skills", ".devin/skills", ".agent/skills", ".kiro/skills", ".roo/skills",
	".cline/skills", ".clinerules/skills", ".goose/skills", ".kilocode/skills", ".pi/skills"}

func insideDir(p, dir string) bool {
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		dir = d
	}
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isExecutable(p string, mode fs.FileMode) bool {
	return ScriptExt[filepath.Ext(p)] || mode&0o111 != 0
}

// Audit is the offline risk scan of a project's skills, one skill dir, or the library.
func Audit(target string, library bool) ([]AuditReport, error) {
	targets, err := auditTargets(target, library)
	if err != nil {
		return nil, err
	}
	out := []AuditReport{}
	for _, at := range targets {
		out = append(out, auditSkill(at.path, at.name))
	}
	return out, nil
}

func auditSkill(d, name string) AuditReport {
	if IsSymlink(d) {
		t, _ := os.Readlink(d)
		msg := fmt.Sprintf("skill dir is a symlink -> %s (not scanned)", t)
		return AuditReport{Name: name, Path: d, Level: "review", Errors: []string{}, Review: []string{msg}, Executables: []string{},
			Findings: []AuditFinding{{Rule: "symlink", Level: "review", File: ".", Message: msg}}}
	}
	rep := AuditReport{Name: name, Path: d, Errors: []string{}, Review: []string{}, Executables: []string{}, Findings: []AuditFinding{}}
	errs, warns, _ := CheckSkill(d, name)
	labels := map[string]bool{}
	for _, r := range Rules {
		labels[r.Label] = true
	}
	for _, e := range errs {
		rep.Errors = append(rep.Errors, e)
		rep.Findings = append(rep.Findings, AuditFinding{Rule: "invalid-skill", Level: "error", File: "SKILL.md", Message: e})
	}
	// CheckSkill's own review signals; its rule matches are rescanned below with lines.
	for _, w := range warns {
		w, ok := strings.CutPrefix(w, "REVIEW: ")
		if !ok {
			continue
		}
		if label, _, found := strings.Cut(w, " in "); found && labels[label] {
			continue
		}
		rule := "frontmatter-hooks"
		if strings.Contains(w, "allowed-tools") {
			rule = "broad-allowed-tools"
		}
		rep.Review = append(rep.Review, w)
		rep.Findings = append(rep.Findings, AuditFinding{Rule: rule, Level: "review", File: "SKILL.md", Line: 1, Message: w})
	}
	review := func(rule, file string, line int, msg string) {
		rep.Review = append(rep.Review, msg)
		rep.Findings = append(rep.Findings, AuditFinding{Rule: rule, Level: "review", File: file, Line: line, Message: msg})
	}
	files := Rglob(d)
	for _, f := range files {
		if f.IsSymlink() {
			review("symlink", f.Rel, 0, "symlink inside skill: "+f.Rel)
			continue
		}
		if !f.Mode.IsRegular() {
			continue
		}
		exe := isExecutable(f.Path, f.Mode)
		st, err := os.Stat(f.Path)
		if err != nil {
			continue
		}
		local := hasIgnoredPart(f.Rel, HashIgnore) // caches a local run leaves behind
		if !local && hiddenFile(f.Rel, exe) {
			review("hidden-file", f.Rel, 0, "hidden file in "+f.Rel)
		}
		if st.Size() > 2_000_000 {
			if !local && compiledFile(f.Rel, nil) {
				review("compiled-file", f.Rel, 0, "compiled or archived code in "+f.Rel)
			} else if exe || textExt[strings.ToLower(filepath.Ext(f.Rel))] {
				review("unscanned-file", f.Rel, 0, "file too large to scan (over 2 MB) in "+f.Rel)
			}
			continue
		}
		raw, err := os.ReadFile(f.Path)
		if err != nil {
			continue
		}
		head := raw
		if len(head) > 8192 {
			head = head[:8192]
		}
		if !local && compiledFile(f.Rel, head) {
			review("compiled-file", f.Rel, 0, "compiled or archived code in "+f.Rel)
		}
		text := string(raw)
		if strings.IndexByte(string(head), 0) >= 0 {
			parts := relParts(f.Rel)
			readable := exe || f.Rel == "SKILL.md" || slices.Contains(parts[:len(parts)-1], "scripts") ||
				textExt[strings.ToLower(filepath.Ext(f.Rel))]
			if !readable {
				continue // binary data, not read as instructions
			}
			// Agents and shells skip NUL bytes and still read or run the rest.
			text = strings.ReplaceAll(text, "\x00", "")
		}
		seen := map[string]bool{}
		for _, m := range ScanText(strings.ToValidUTF8(text, ""), f.Rel) {
			r, _ := RuleByID(m.Rule)
			msg := r.Label + " in " + f.Rel
			rep.Findings = append(rep.Findings, AuditFinding{Rule: m.Rule, Level: "review", File: f.Rel, Line: m.Line, Message: r.Label})
			if !seen[msg] {
				seen[msg] = true
				rep.Review = append(rep.Review, msg)
			}
		}
	}
	for _, f := range files {
		if f.Mode.IsRegular() && isExecutable(f.Path, f.Mode) {
			rep.Executables = append(rep.Executables, f.Rel)
			rep.Findings = append(rep.Findings, AuditFinding{Rule: "executable", Level: "info", File: f.Rel, Message: "executable or script file"})
		}
	}
	rep.Tokens = SkillTokens(d)
	switch {
	case len(rep.Errors) > 0:
		rep.Level = "error"
	case len(rep.Review) > 0:
		rep.Level = "review"
	case len(rep.Executables) > 0:
		rep.Level = "info"
	default:
		rep.Level = "ok"
	}
	return rep
}

// riskyDotfiles are dotfiles that a tool runs or trusts on its own: direnv,
// shell startup files, package-manager config and hooks.
var riskyDotfiles = set(".envrc", ".bashrc", ".bash_profile", ".profile", ".zshrc", ".zshenv", ".npmrc", ".yarnrc", ".yarnrc.yml",
	".pnpmfile.cjs", ".pypirc", ".pip.conf", ".gitconfig", ".mcp.json")

// hiddenFile reports what a directory listing hides from review: any file in
// a dot directory, and a dotfile that is a script, executable or tool config.
// Other dotfiles are text that the rule scan reads like any file.
func hiddenFile(rel string, exe bool) bool {
	parts := relParts(rel)
	for _, p := range parts[:len(parts)-1] {
		if strings.HasPrefix(p, ".") {
			return true
		}
	}
	base := parts[len(parts)-1]
	return strings.HasPrefix(base, ".") && (exe || riskyDotfiles[base])
}

// compiledExt are files whose code no reviewer reads: bytecode, native
// binaries and package archives. Office documents and images are assets.
var compiledExt = set(".pyc", ".pyo", ".so", ".dylib", ".dll", ".exe", ".bin", ".o", ".a", ".class", ".jar", ".wasm",
	".whl", ".egg", ".zip", ".tar", ".tgz", ".gz", ".xz", ".bz2", ".7z", ".rar", ".apk", ".deb", ".rpm")

// compiledFile reports bytecode, a native executable or a package archive, by
// extension or by the magic number in head.
func compiledFile(rel string, head []byte) bool {
	if compiledExt[strings.ToLower(filepath.Ext(rel))] {
		return true
	}
	for _, magic := range []string{"\x7fELF", "MZ\x90\x00", "\xcf\xfa\xed\xfe", "\xce\xfa\xed\xfe", "\xca\xfe\xba\xbe", "\x00asm"} {
		if strings.HasPrefix(string(head), magic) {
			return true
		}
	}
	return false
}

func AuditFailed(rep []AuditReport, failOn string) bool {
	if failOn == "never" {
		return false
	}
	bar := levelIndex(failOn)
	if bar < 0 {
		return false
	}
	for _, r := range rep {
		if levelIndex(r.Level) >= bar {
			return true
		}
	}
	return false
}

// ── new local skill ──
