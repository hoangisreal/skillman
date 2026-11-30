// Package cli implements every skillman command. All commands are non-interactive; read commands take
// --json so coding agents (Claude Code, Codex, OpenCode) can drive skillman as reliably as a person.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/hoangisreal/skillman/internal/core"
)

// Version is set by the build (-ldflags "-X .../cli.Version=...").
var Version = "0.5.0"

// versionString adds the Git revision of the build, so two builds of the
// same release can be told apart (doctor --self compares them).
func versionString() string {
	v := "skillman " + Version
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return v
	}
	rev, dirty := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if len(rev) >= 7 {
		v += " (" + rev[:7]
		if dirty {
			v += ", modified"
		}
		v += ")"
	}
	return v
}

// TUI is installed by main to avoid an import cycle (cli <- tui).
var TUI func(project string) error

var stdout io.Writer = os.Stdout
var stderr io.Writer = os.Stderr

// ── args ──

type Args struct {
	Pos   []string
	vals  map[string][]string
	bools map[string]bool
}

func (a *Args) Has(k string) bool { return a.bools[k] || len(a.vals[k]) > 0 }

func (a *Args) Str(k, def string) string {
	if v := a.vals[k]; len(v) > 0 {
		return v[len(v)-1]
	}
	return def
}

// List returns every value of a repeatable flag; comma-separated values are split.
func (a *Args) List(k string) []string {
	var out []string
	for _, v := range a.vals[k] {
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
	}
	return out
}

func (a *Args) Int(k string, def int) int {
	if v := a.Str(k, ""); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// A trailing "=" declares a required value. Grouped commands also validate
// each option against the chosen subcommand, including flags before its name.
func (c *command) parse(argv []string) (*Args, error) {
	flags := strings.Fields(c.flags)
	for _, spec := range subcommandFlags[c.name] {
		flags = append(flags, strings.Fields(spec)...)
	}
	a := &Args{vals: map[string][]string{}, bools: map[string]bool{}}
	var used []string
	for i := 0; i < len(argv); i++ {
		s := argv[i]
		if s == "--" {
			a.Pos = append(a.Pos, argv[i+1:]...)
			break
		}
		if !isOption(s) {
			a.Pos = append(a.Pos, s)
			continue
		}
		key, v, inline := strings.Cut(strings.TrimPrefix(s[1:], "-"), "=")
		switch {
		case slices.Contains(flags, key+"="):
			if !inline {
				if i+1 == len(argv) || isOption(argv[i+1]) {
					return nil, fmt.Errorf("missing value for %s", s)
				}
				i++
				v = argv[i]
			}
			if strings.TrimSpace(v) == "" && key != "task" {
				return nil, fmt.Errorf("missing value for %s", s)
			}
			a.vals[key] = append(a.vals[key], v)
			used = append(used, key+"=")
		case slices.Contains(flags, key):
			if inline {
				return nil, fmt.Errorf("flag %s does not take a value", s)
			}
			a.bools[key] = true
			used = append(used, key)
		case c.name == "search" && !strings.HasPrefix(s, "--"):
			a.Pos = append(a.Pos, s) // search query exclusion, e.g. -react
		default:
			return nil, fmt.Errorf("unknown flag %s for %s", s, c.name)
		}
	}
	if subs := subcommandFlags[c.name]; subs != nil {
		sub := defaultSubcommand[c.name]
		if len(a.Pos) > 0 {
			sub = a.Pos[0]
		}
		if sub != "" {
			spec, ok := subs[sub]
			if !ok {
				return nil, fmt.Errorf("unknown %s subcommand %q", c.name, sub)
			}
			allowed := strings.Fields(c.flags + " " + spec)
			for _, key := range used {
				if !slices.Contains(allowed, key) {
					return nil, fmt.Errorf("unexpected flag --%s for %s %s", strings.TrimSuffix(key, "="), c.name, sub)
				}
			}
		}
	}
	for _, key := range intFlags {
		for _, v := range a.vals[key] {
			if _, err := strconv.Atoi(v); err != nil {
				return nil, fmt.Errorf("--%s expects a whole number, got %q", key, v)
			}
		}
	}
	return a, nil
}

// defaultSubcommand is what a grouped command runs without a subcommand
// (the others print their help), so its flags are checked against that one.
var defaultSubcommand = map[string]string{"trash": "list"}

// intFlags are read with Args.Int, which would otherwise fall back to the default.
var intFlags = []string{"limit", "extra", "j", "max-per-repo", "max-tokens"}

func wantsHelp(argv []string) bool {
	for _, arg := range argv {
		if arg == "--" {
			break
		}
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	return false
}

func isOption(s string) bool { return len(s) > 1 && s[0] == '-' && !isNumber(s) }

func isNumber(s string) bool { _, err := strconv.Atoi(s); return err == nil }

// ── output helpers ──

func outf(format string, a ...any) { fmt.Fprintf(stdout, format, a...) }
func errfln(format string, a ...any) {
	fmt.Fprintf(stderr, format+"\n", a...)
}

func printJSON(v any) {
	b, err := core.MarshalPy(v, 2)
	if err != nil {
		errfln("skillman: %v", err)
		return
	}
	stdout.Write(b)
}

// printResults prints ✓/✗ lines; returns 1 when any failed.
func printResults(rs []core.Result) int {
	rc := 0
	for _, r := range rs {
		if r.OK {
			outf("✓ %s: %s\n", r.Name, r.Message)
		} else {
			fmt.Fprintf(stderr, "✗ %s: %s\n", r.Name, r.Message)
			rc = 1
		}
	}
	return rc
}

func resultsOut(a *Args, rs []core.Result, err error) int {
	if err != nil {
		return fail(err)
	}
	if rs == nil {
		rs = []core.Result{}
	}
	if a.Has("json") {
		ok := true
		for _, r := range rs {
			ok = ok && r.OK
		}
		printJSON(map[string]any{"ok": ok, "results": rs})
		if ok {
			return 0
		}
		return 1
	}
	if len(rs) == 0 {
		outf("(nothing to do)\n")
	}
	return printResults(rs)
}

func fail(err error) int {
	var se *core.SkillError
	if errors.As(err, &se) {
		errfln("skillman: %s", se.Msg)
	} else {
		if !strings.Contains(err.Error(), core.SandboxHint) {
			err = core.ExplainFSError(err)
		}
		errfln("skillman: %v", err)
	}
	return 1
}

func usage(msg string) int {
	errfln("usage: %s", msg)
	return 2
}

// projectDir: -C, else the first positional (when it is a directory), else ".".
func projectDir(a *Args, posIsDir bool) (string, error) {
	d := a.Str("C", "")
	if d == "" && posIsDir && len(a.Pos) > 0 {
		d = a.Pos[0]
	}
	return core.ResolveProject(d, false)
}

// ── dispatch ──

type command struct {
	name, args, help string
	flags, target    string
	prefix           []string
	run              func(a *Args) int
	hidden           bool
}

var commands []command

func reg(name, args, help, flags string, run func(a *Args) int) {
	commands = append(commands, command{name: name, args: args, help: help, flags: flags, run: run})
}

func alias(name, target string, prefix ...string) {
	commands = append(commands, command{name: name, hidden: true, target: target, prefix: prefix})
}

func find(name string) *command {
	for i := range commands {
		if commands[i].name == name {
			return &commands[i]
		}
	}
	return nil
}

// Run executes argv[1:] as invoked through prog (argv[0]); returns the exit code.
func Run(prog string, argv []string) int {
	switch filepath.Base(prog) {
	case "skill-add":
		return skillAdd(argv)
	case "skill-search":
		if len(argv) == 0 {
			return usage("skill-search <term>...")
		}
		argv = append([]string{"search", "--legacy"}, argv...)
	}
	if len(argv) == 0 {
		return runTUI("")
	}
	name := argv[0]
	if name == "-h" || name == "--help" || name == "help" {
		if len(argv) > 1 {
			return helpFor(argv[1])
		}
		printHelp()
		return 0
	}
	if name == "--version" {
		name = "version"
	}
	c := find(name)
	if c == nil {
		if core.IsDir(name) && len(argv) == 1 {
			return runTUI(name)
		}
		errfln("skillman: unknown command %q (see: skillman help)", name)
		return 2
	}
	rest := argv[1:]
	if c.target != "" {
		rest = append(slices.Clone(c.prefix), rest...)
		c = find(c.target)
	}
	if wantsHelp(rest) {
		return helpFor(c.name)
	}
	a, err := c.parse(rest)
	if err != nil {
		return usage(err.Error())
	}
	if minPos, ok := autoInit[c.name]; ok && len(a.Pos) >= minPos {
		if err := ensureLibrary(); err != nil {
			return fail(err)
		}
	}
	return c.run(a)
}

// autoInit lists the commands that create the library on first use instead of
// failing (or, for import, leaving a library without packs and history), with the
// positional arguments each needs: a bare `skillman add` is a usage error and
// creates nothing.
var autoInit = map[string]int{"add": 1, "import": 1, "import-lock": 0, "info": 1, "search": 1, "bootstrap": 0, "setup": 0,
	"recommend": 0, "suggest": 0, "browse": 0}

func runTUI(dir string) int {
	if TUI == nil {
		return fail(fmt.Errorf("TUI not available in this build"))
	}
	p, err := core.ResolveProject(orDot(dir), dir == "")
	if err != nil {
		return fail(err)
	}
	if err := ensureLibrary(); err != nil {
		return fail(err)
	}
	if err := TUI(p); err != nil {
		return fail(err)
	}
	return 0
}

func orDot(s string) string {
	if s == "" {
		return "."
	}
	return s
}

func helpFor(name string) int {
	c := find(name)
	if c == nil {
		errfln("skillman: unknown command %q", name)
		return 2
	}
	if c.target != "" {
		return helpFor(c.target)
	}
	outf("skillman %s %s\n\n%s\n", c.name, c.args, c.help)
	return 0
}

// helpGroups orders the top-level help by task; unlisted commands go under Other.
var helpGroups = []struct {
	title    string
	commands []string
}{
	{"Getting started", []string{"setup", "add", "recommend", "search", "info", "browse", "tui"}},
	{"Project", []string{"status", "update", "remove", "diff", "pin", "unpin", "adopt", "new", "suggest", "trust", "agents-md", "repair-links", "export", "projects", "update-projects"}},
	{"CI and security", []string{"audit", "lint", "verify", "doctor"}},
	{"Library and upstream", []string{"import", "import-lock", "library", "upstream", "pack", "bootstrap", "trash", "taxonomy", "init", "agent-setup", "version"}},
}

func printHelp() {
	outf(`skillman %s — cold skill library manager for coding agents (Claude Code, Codex, OpenCode)

Usage: skillman [project-dir]          open the TUI (default: git root of the current dir)
       skillman <command> [args]       read commands take --json; only setup asks, and only on a terminal

Library: %s   (set SKILL_LIBRARY to change; created on first use)
`, Version, core.LIB)
	listed := map[string]bool{}
	show := func(c command) {
		listed[c.name] = true
		head := c.name
		if c.args != "" {
			head += " " + c.args
		}
		first := strings.SplitN(c.help, "\n", 2)[0]
		if len(head) > 44 {
			outf("  %s\n  %-44s %s\n", head, "", first)
		} else {
			outf("  %-44s %s\n", head, first)
		}
	}
	for _, g := range helpGroups {
		outf("\n%s:\n", g.title)
		for _, name := range g.commands {
			if c := find(name); c != nil && !c.hidden {
				show(*c)
			}
		}
	}
	other := false
	for _, c := range commands {
		if !c.hidden && !listed[c.name] {
			if !other {
				outf("\nOther:\n")
				other = true
			}
			show(c)
		}
	}
	outf(`
Aliases kept from skillcore.py: install, uninstall, packs, expand, validate-packs, update-library,
rebuild-index, rollback, lib-pin, lib-unpin. skill-add and skill-search work as before.
Details: skillman help <command>
`)
}
