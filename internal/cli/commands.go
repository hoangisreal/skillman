package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/hoangisreal/skillman"
	"github.com/hoangisreal/skillman/internal/core"
	"github.com/hoangisreal/skillman/internal/search"
)

var subcommandFlags = map[string]map[string]string{
	"pack": {
		"list": "vendor all v", "ls": "vendor all v", "show": "",
		"create": "d= description= extends=", "new": "d= description= extends=",
		"delete": "", "rm-pack": "", "rename": "", "mv": "", "describe": "",
		"extends": "", "add": "", "rm": "", "remove": "",
	},
	"library": {
		"check": "pack= log json", "apply": "pack= log allow-risky no-commit json",
		"auto-safe": "pack= log no-commit json", "pending": "json", "duplicates": "json",
		"rollback": "", "pin": "json", "unpin": "json", "build-packs": "",
		"rebuild-index": "no-index v json", "validate": "no-index strict v json",
		"new": "d= description= from-file= lang= no-commit",
	},
	"upstream": {
		"verify": "j= catalog= json", "candidates": "ticked new json",
		"tick":   "tier= max-per-repo= repo= pack= reset line= untick",
		"import": "dry-run update rename-collisions allow-risky json",
	},
	"trash": {"list": "", "restore": "", "empty": "yes"},
}

func init() {
	core.EmbeddedCatalog, _ = skillman.Assets.ReadFile("staging/catalog.json")
	reg("version", "", "Print the build version.", "", func(a *Args) int {
		if len(a.Pos) != 0 {
			return usage("skillman version")
		}
		outf("%s\n", versionString())
		return 0
	})
	// discovery
	reg("search", "<words…> [--domain D] [--stack S] [--limit N] [-C dir] [--json]",
		"Search library skills (ranked: name, then description).\n"+
			"Query syntax: words · -word (exclude) · tag:web · src:redis · pack:core · domain:backend · stack:vue ·\n"+
			"nopack · installed · notinstalled (states are read from -C dir, default .).", "domain= stack= limit= C= json legacy", cmdSearch)
	reg("info", "<skill> [--body] [-C dir] [--json]",
		"Show one skill: description, source, domain/stacks, packs, token cost, project state; --body adds SKILL.md.",
		"C= body json", cmdInfo)
	reg("browse", "[--domain D] [--stack S] [-C dir] [--json]",
		"Skills grouped by domain › stack (the TUI Browse tab). Stacks used by the project are marked ★.",
		"domain= stack= C= json", cmdBrowse)
	reg("recommend", "[dir] [--stack ID]… [--task words] [--limit N] [--extra N] [--brief] [--json]",
		"Recommend skills for a project: detected packs with their skills, plus up to N (default 5, -1 = all)\n"+
			"other library skills of the same stacks. Shows what is installed and the token cost.",
		"stack= task= limit= extra= C= brief json", cmdRecommend)
	reg("setup", "[dir] [-C dir] [--pack P]… [--dry-run] [--yes] [--allow-risky] [--json]",
		"Set up a project in one step: detect its stacks, import the packs' missing skills from pinned upstream "+
			"sources (license and audit gates apply), then install them. Shows the plan first; --yes applies it.",
		"C= pack= dry-run yes allow-risky json", cmdSetup)
	reg("suggest", "[dir] [--json]", "Suggest packs from the project's manifests (package.json, pyproject.toml, go.mod, …).",
		"C= json", cmdSuggest)
	reg("taxonomy", "[--default] [--json]",
		"Print the domain/stack taxonomy. --default prints the built-in YAML to start $SKILL_LIBRARY/taxonomy.yaml.",
		"default json", cmdTaxonomy)

	// project
	reg("add", "<skill|@pack>… | <owner/repo>[@ref] --skill NAME… [dir] [-C dir] [--force] [--dry-run] [--json]",
		"Copy skills and packs into a project (.agents/skills + .claude/skills link + manifest). "+
			"add <owner/repo>[@ref] --skill NAME imports from GitHub first (audited, pinned); add https://site --skill NAME imports from a well-known index.", "C= force dry-run json skill= commit= allow-risky", cmdAdd)
	reg("remove", "<skill|@pack>… [-C dir] [--json]",
		"Remove skills or a pack from a project (to trash; skills still used by another pack stay).", "C= json", cmdRemove)
	reg("status", "[dir] [-C dir] [--agents [--include-global]] [--json]", "Project skill state, or on-disk skill locations by agent with --agents.",
		"C= agents include-global json", cmdStatus)
	reg("doctor", "[dir] [--self] [--json]", "Check links, drift, shadowing by global skills and the description token budget. --self checks the installed binary, its PATH links, the library and agent setup instead.",
		"C= self json", cmdDoctor)
	reg("verify", "[dir] [--json]", "CI check: committed skills match the manifest hashes (needs no library).",
		"C= json", cmdVerify)
	reg("audit", "[dir|skill-dir] [-C dir] [--library] [--fail-on review|error|never] [--max-tokens N] [--format text|json|sarif] [-q] [--json]",
		"Offline risk scan of every agent skill folder (.agents, .claude, .cursor, .github, .gemini, …): hooks, downloads run "+
			"by a shell or saved then run, credential reads, writes to global agent config, registry overrides, hidden Unicode, "+
			"HTML-comment instructions, image exfiltration, env exfiltration, hidden files, compiled code, symlinks, executables. --format sarif feeds GitHub code scanning; --max-tokens fails when descriptions exceed N.",
		"C= fail-on= max-tokens= format= library q json", cmdAudit)
	reg("lint", "[dir|skill-dir] [-C dir] [--library] [--min-score N] [-q] [--json]",
		"Static quality score (0-100) of each skill: a description that says when to use it, length limits, body size, "+
			"broken links. Also lists skills whose descriptions would trigger on the same requests. --min-score fails below N.",
		"C= min-score= library q json", cmdLint)
	reg("diff", "<skill> [-C dir]", "Compare library and project copies. For project-only skills, check the recorded manifest hash.", "C=", cmdDiff)
	reg("update", "[skills…] [-C dir] [--force] [--dry-run] [--json]",
		"Refresh outdated project copies from the library. Use --dry-run to preview and --force to allow replacing local edits.", "C= force dry-run json", cmdUpdate)
	reg("update-projects", "[--dry-run] [--json]", "Refresh outdated skills in every registered project.", "dry-run json", cmdUpdateProjects)
	reg("adopt", "[skills…] [-C dir] [--project] [--json]", "Track skills copied into .agents/skills before the manifest existed. --project tracks them as project skills that do not follow the library.",
		"C= project json", cmdAdopt)
	reg("new", "<skill> [--project] [-C dir] [-d DESC] [--from-file FILE] [--lang en|vi] [--no-commit]",
		"Scaffold a skill: in the library, or with --project only in this project (tracked by its manifest, invisible to other projects). --from-file takes a SKILL.md or Markdown body.",
		"C= d= description= from-file= lang= project no-commit", cmdNew)
	reg("pin", "<skills…> [-C dir] [--json]", "Keep a project copy as it is (skipped by update, accepted by verify).",
		"C= json", func(a *Args) int { return cmdPin(a, true) })
	reg("unpin", "<skills…> [-C dir] [--json]", "Undo pin.", "C= json", func(a *Args) int { return cmdPin(a, false) })
	reg("repair-links", "[dir] [--mode copy|symlink] [--dry-run] [--json]", "Repair Claude skill links or managed copies.", "C= mode= dry-run json", cmdRepairLinks)
	reg("export", "[-C dir] [--format markdown] [--output file] [--force]", "Export a Markdown list of installed project skills.", "C= format= output= force", cmdExport)
	reg("import-lock", "[skills-lock.json|agents.lock] [-C dir] [--dry-run] [--allow-risky] [--json]",
		"Move a project from npx skills (skills-lock.json) or dotagents (agents.lock) to skillman: import each pinned skill "+
			"into the library through the license and audit gates, then adopt the existing copy or install it.",
		"C= dry-run allow-risky json", cmdImportLock)
	reg("agents-md", "[dir] [-C dir] [--file AGENTS.md] [--check] [--json]",
		"Write the project's skill list into AGENTS.md between skillman markers, for agents that read AGENTS.md but not "+
			".agents/skills. --check exits 1 when the list is out of date (for CI).",
		"C= file= check json", cmdAgentsMD)
	reg("trust", "[dir] [-C dir] [--add owner|owner/repo|host]… [--remove X]… [--clear] [--json]",
		"Show or set the project's trust policy: upstream sources its skills may come from (kept in the manifest). "+
			"Without one, every source is allowed; local and project-only skills always are.",
		"C= add= remove= clear json", cmdTrust)
	reg("projects", "[--json]", "Projects registered by skillman (where skills were installed).", "json", cmdProjects)

	// packs
	reg("pack", "list|show|create|delete|rename|describe|extends|add|rm …",
		"Manage packs:\n"+
			"  pack list [--vendor] [-v] [--json]          pack show <pack> [--json]\n"+
			"  pack create <pack> [skills…] [-d DESC] [--extends a,b]\n"+
			"  pack add <pack> <skills…>                   pack rm <pack> <skills…>\n"+
			"  pack describe <pack> <description…>         pack extends <pack> [packs…]\n"+
			"  pack rename <old> <new>                     pack delete <pack>   (to trash)",
		"json", cmdPack)

	// library
	reg("import", "<owner/repo|GitHub URL|https://site> [--list] [--skill name ...] [--commit SHA | --digest name=sha256:…] [-C project] [--dry-run] [--allow-risky] [--json]",
		"Discover and import skills into the library from Git, or from a site's /.well-known/agent-skills/ index (digest-verified). "+
			"Supply -C to also install the selected skills into a project.",
		"skill= commit= digest= C= list dry-run allow-risky json", cmdImport)
	reg("library", "check|apply|auto-safe|pending|rollback|pin|unpin|rebuild-index|validate|new|build-packs|duplicates …",
		"Manage the library and upstream updates:\n"+
			"  library duplicates [--json]                            near-duplicate skills and their description cost\n"+
			"  library check [skills…] [--pack P] [--log] [--json]     read-only upstream check\n"+
			"  library apply [skills…] [--allow-risky] [--no-commit]   apply changed skills (asks nothing: be sure)\n"+
			"  library auto-safe                                       apply safe updates, queue risky ones\n"+
			"  library pending [--json]                                risky updates waiting for review\n"+
			"  library rollback <skill>                                restore the previous version and pin it\n"+
			"  library pin|unpin <skills…>                             freeze a skill against upstream updates\n"+
			"  library rebuild-index · library validate [--strict] [-v] · library build-packs\n"+
			"  library new <skill> [-d DESC] [--from-file F] [--lang en|vi] [--no-commit]  scaffold and commit a local skill",
		"", cmdLibrary)
	reg("upstream", "verify|candidates|tick|import …",
		"Import pipeline:\n"+
			"  upstream verify [repos.txt] [-j 8] [--catalog FILE]  sparse-clone upstream repos, list candidate skills\n"+
			"  upstream candidates [words] [--ticked] [--new] [--json]\n"+
			"  upstream tick [--tier T] [--max-per-repo N] [--repo R]… [--pack P]… [--reset] [--line N]… [--untick]\n"+
			"  upstream import [--dry-run] [--update] [--rename-collisions] [--allow-risky]",
		"", cmdUpstream)
	reg("trash", "list|restore <id>|empty --yes [ids…] [-C dir] [--json]", "Removed project copies and deleted packs. Use -C to include the project's fallback trash.", "C= json", cmdTrash)

	// setup
	reg("init", "", "Create or refresh the library at $SKILL_LIBRARY: starter packs, repos.txt, the skillman skill, git.",
		"", cmdInit)
	reg("bootstrap", "--pack <core|web-vue|postgres> [--dry-run] [--allow-risky] [--json]", "Preview or import missing starter skills into the library from pinned sources.", "pack= dry-run allow-risky json", cmdBootstrap)
	reg("agent-setup", "[--dry-run] [--remove] [--no-claude] [--no-codex]",
		"Link the skillman skill into ~/.claude/skills (Claude Code, OpenCode) and ~/.agents/skills (Codex),\n"+
			"so coding agents can use skillman in any project. Never overwrites a real directory.", "dry-run remove no-claude no-codex", cmdAgentSetup)
	reg("tui", "[dir]", "Open the terminal UI (same as running skillman without a command).", "", func(a *Args) int {
		d := ""
		if len(a.Pos) > 0 {
			d = a.Pos[0]
		}
		return runTUI(d)
	})

	// skillcore.py-compatible aliases
	alias("install", "add")
	alias("uninstall", "remove")
	alias("packs", "pack", "list")
	alias("rebuild-index", "library", "rebuild-index")
	alias("rollback", "library", "rollback")
	alias("lib-pin", "library", "pin")
	alias("lib-unpin", "library", "unpin")
	commands = append(commands,
		command{name: "expand", args: "<packs…>", help: "List the skills in each pack.", hidden: true, run: cmdExpand},
		command{name: "validate-packs", help: "Validate library pack definitions.", hidden: true, run: cmdValidatePacks},
		command{name: "update-library", hidden: true, args: "[--check|--apply|--auto-safe] [--pack P]", help: "Check or update the library.", flags: "pack= check apply auto-safe log allow-risky no-commit json", run: cmdUpdateLibraryCompat},
	)
}

// ───────────── discovery ─────────────

func loadIndex() ([]core.IndexRow, error) {
	return core.NewRecommendationCatalog().Index()
}

func stateMap(dir string) map[string]string {
	out := map[string]string{}
	if dir == "" {
		return out
	}
	for _, s := range core.ProjectStatus(dir) {
		out[s.Name] = s.State
	}
	return out
}

func buildIndex(dir string) (*search.Index, error) {
	rows, err := loadIndex()
	if err != nil {
		return nil, err
	}
	return search.Build(rows, core.PacksBySkill(), stateMap(dir), core.LoadTaxonomy()), nil
}

func cmdSearch(a *Args) int {
	if len(a.Pos) == 0 && !a.Has("domain") && !a.Has("stack") {
		return usage("skillman search <words…> [--domain D] [--stack S] [--json]")
	}
	dir := ""
	if a.Has("C") || strings.Contains(strings.Join(a.Pos, " "), "installed") {
		d, err := core.ResolveProject(a.Str("C", "."), false)
		if err != nil {
			return fail(err)
		}
		dir = d
	}
	ix, err := buildIndex(dir)
	if err != nil {
		return fail(err)
	}
	qs := strings.Join(a.Pos, " ")
	if v := a.Str("domain", ""); v != "" {
		qs += " domain:" + v
	}
	if v := a.Str("stack", ""); v != "" {
		qs += " stack:" + v
	}
	hits := ix.Search(search.Parse(qs), nil)
	if n := a.Int("limit", 0); n > 0 && len(hits) > n {
		hits = hits[:n]
	}
	if a.Has("json") {
		type hit struct {
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Source      string   `json:"source"`
			Domain      string   `json:"domain"`
			Stacks      []string `json:"stacks"`
			Packs       []string `json:"packs"`
			State       string   `json:"state,omitempty"`
		}
		out := []hit{}
		for _, i := range hits {
			d := ix.Docs[i]
			out = append(out, hit{d.Row.Name, d.Row.Description, d.Row.Source, d.Row.Domain, nzs(d.Row.Stacks), nzs(d.StackPacks), d.State})
		}
		printJSON(map[string]any{"query": qs, "count": len(out), "skills": out})
		return 0
	}
	if len(hits) == 0 {
		errfln("no matches")
		return 1
	}
	legacy := a.Has("legacy")
	for _, i := range hits {
		d := ix.Docs[i]
		desc := d.Row.Description
		if len([]rune(desc)) > 110 {
			desc = string([]rune(desc)[:107]) + "..."
		}
		if legacy {
			outf("%-34s [%s] %s\n", d.Row.Name, strings.Join(d.Row.Tags, ","), desc)
			continue
		}
		cls := d.Row.Domain
		if len(d.Row.Stacks) > 0 {
			cls += "/" + strings.Join(d.Row.Stacks, ",")
		}
		st := ""
		if d.State != "" {
			st = " (" + d.State + ")"
		}
		outf("%-34s [%s]%s %s\n", d.Row.Name, cls, st, desc)
	}
	return 0
}

func nzs(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

func cmdInfo(a *Args) int {
	if len(a.Pos) != 1 {
		return usage("skillman info <skill> [--body] [--json]")
	}
	name := a.Pos[0]
	if err := core.CheckName(name); err != nil {
		return fail(err)
	}
	proj, err := projectDir(a, false)
	if err != nil {
		return fail(err)
	}
	status, _, err := core.InspectProject(proj)
	if err != nil {
		return fail(err)
	}
	skill := core.StatusMap(status)[name]
	state := skill.State
	d := filepath.Join(core.SKILLS, name)
	if skill.Scope == core.ProjectSource {
		if state == "missing" || state == "invalid" {
			return fail(fmt.Errorf("%s is %s in the project", name, state))
		}
		d = core.Dest(proj, name)
	}
	if !core.IsFile(filepath.Join(d, "SKILL.md")) {
		return fail(fmt.Errorf("%s is not in the library (try: skillman search %s)", name, strings.Split(name, "-")[0]))
	}
	errs, warns, row := core.CheckSkill(d, name)
	if row == nil {
		row = &core.IndexRow{Name: name}
	}
	pbs := core.PacksBySkill()
	if skill.Scope == core.ProjectSource {
		row.Source = core.ProjectSource
		delete(pbs, name)
	}
	core.LoadTaxonomy().Classify(row, pbs[name])
	src := core.LoadMap(filepath.Join(d, "SOURCE.json"))
	if full := core.FullDescription(d); full != "" {
		row.Description = full
	}
	var similar []core.Similar
	if skill.Scope != core.ProjectSource {
		similar = core.WithTokens(core.SimilarSkills(core.LoadIndex(), []string{name})[name])
	}
	if similar == nil {
		similar = []core.Similar{}
	}
	info := map[string]any{
		"similar": similar,
		"name":    name, "description": row.Description, "source": row.Source, "commit": src["commit"],
		"domain": row.Domain, "stacks": nzs(row.Stacks), "tags": row.Tags, "packs": nzs(pbs[name]),
		"tokens": core.SkillTokens(d), "lines": row.Lines, "has_scripts": row.HasScripts, "path": d,
		"errors": nzs(errs), "warnings": nzs(warns), "project": proj, "state": state,
		"install": "skillman add " + name,
	}
	if skill.Scope == core.ProjectSource {
		delete(info, "install")
		info["commit"] = nil
	}
	body := ""
	if a.Has("body") {
		body, err = core.ReadText(filepath.Join(d, "SKILL.md"))
		if err != nil {
			return fail(err)
		}
		info["body"] = body
	}
	if a.Has("json") {
		printJSON(info)
		return 0
	}
	outf("%s  (%s)\n%s\n\n", name, row.Source, row.Description)
	outf("domain: %s · stacks: %s\npacks: %s\ntokens ≈ %d · %d lines · scripts: %v\n", row.Domain,
		strings.Join(row.Stacks, ", "), strings.Join(pbs[name], ", "), core.SkillTokens(d), row.Lines, row.HasScripts)
	if state != "" {
		outf("in project %s: %s\n", proj, state)
	} else {
		outf("install: skillman add %s\n", name)
	}
	for _, s := range similar {
		outf("note: %s (%s)\n", core.SimilarNote(s, core.SkillTokens(d)), s.Reason)
	}
	for _, e := range errs {
		outf("ERROR %s\n", e)
	}
	for _, w := range warns {
		outf("WARN  %s\n", w)
	}
	if body != "" {
		outf("\n%s", body)
	}
	return 0
}

func cmdBrowse(a *Args) int {
	rows, err := loadIndex()
	if err != nil {
		return fail(err)
	}
	tax := core.LoadTaxonomy()
	proj, _ := core.ResolveProject(a.Str("C", "."), false)
	det := core.DetectedStacks(core.ProjectSignals(proj), tax)
	tree := core.BuildTree(rows, tax, det, core.PacksBySkill())
	dom, stk := a.Str("domain", ""), a.Str("stack", "")
	var sel []core.DomainNode
	for _, d := range tree {
		if dom != "" && !strings.HasPrefix(d.ID, dom) {
			continue
		}
		if stk != "" {
			var ss []core.StackNode
			for _, s := range d.Stacks {
				if s.ID == stk || strings.HasPrefix(s.ID, stk) {
					ss = append(ss, s)
				}
			}
			if len(ss) == 0 {
				continue
			}
			d.Stacks = ss
		}
		sel = append(sel, d)
	}
	if a.Has("json") {
		if sel == nil {
			sel = []core.DomainNode{}
		}
		printJSON(map[string]any{"project": proj, "domains": sel})
		return 0
	}
	if len(sel) == 0 {
		errfln("no matching domain/stack (see: skillman browse)")
		return 1
	}
	detail := dom != "" || stk != ""
	for _, d := range sel {
		star := " "
		if d.Detected {
			star = "★"
		}
		outf("%s %-34s %4d  %s\n", star, d.Title, len(d.Skills), d.ID)
		for _, s := range d.Stacks {
			if len(s.Skills) == 0 && !detail {
				continue
			}
			star := " "
			if s.Detected {
				star = "★"
			}
			outf("   %s %-31s %4d  %s\n", star, s.Title, len(s.Skills), s.ID)
			if detail {
				outf("       %s\n", strings.Join(s.Skills, " "))
			}
		}
		if len(d.Other) > 0 {
			outf("     %-31s %4d\n", "(other)", len(d.Other))
			if detail {
				outf("       %s\n", strings.Join(d.Other, " "))
			}
		}
	}
	if !detail {
		outf("\ndetails: skillman browse --stack <id> · skillman search stack:<id> · ★ = used by %s\n", proj)
	}
	return 0
}

func cmdRecommend(a *Args) int {
	d, err := projectDir(a, true)
	if err != nil {
		return fail(err)
	}
	catalog := core.NewRecommendationCatalog()
	ids := a.List("stack")
	if a.Has("stack") && len(ids) == 0 {
		return usage("--stack requires a taxonomy stack ID")
	}
	declared, err := catalog.DeclaredSignals(ids)
	if err != nil {
		return usage(err.Error())
	}
	rows, libraryErr := catalog.Index()
	if libraryErr != nil && (core.IsDir(core.SKILLS) || core.MissingDirObstacle(core.SKILLS) != nil) {
		return fail(libraryErr)
	}
	limit, err := strconv.Atoi(a.Str("limit", "5"))
	if err != nil || limit < 1 || (a.Has("limit") && a.Str("limit", "") == "") {
		return usage("--limit requires a positive integer")
	}
	brief := a.Has("brief")
	rec := search.Rank(catalog, d, rows, a.Str("task", ""), limit, a.Int("extra", 5), brief, declared...)
	if rec.Err != nil {
		return fail(rec.Err)
	}
	if libraryErr != nil && len(rec.Rows) == 0 {
		return fail(libraryErr)
	}
	if a.Has("json") {
		if brief {
			out := map[string]any{"project": rec.Project, "budget": rec.Budget, "shortlist": rec.Shortlist, "install_args": rec.InstallArgs, "install_tokens": rec.InstallTokens}
			if rec.Message != "" {
				out["message"] = rec.Message
			}
			if len(rec.Upstream) > 0 {
				out["upstream"] = rec.Upstream
			}
			printJSON(out)
		} else {
			printJSON(rec)
		}
		return 0
	}
	outf("project: %s\n", d)
	if rec.Message != "" {
		outf("%s\n", rec.Message)
	}
	for _, c := range rec.Shortlist {
		outf("  %-32s +%dt · %s (%s) %s\n", c.Name, c.AddedTokens, c.Reason, c.Evidence, c.State)
	}
	for _, u := range rec.Upstream {
		outf("  upstream: %-24s %s · skillman %s\n", u.Name, u.Repo, strings.Join(u.PreviewArgs, " "))
	}
	if brief {
		return 0
	}
	if len(rec.Groups) == 0 {
		outf("no stack detected (try: skillman browse, skillman search <words>)\n")
		return 0
	}
	for _, g := range rec.Groups {
		mark := ""
		if g.Installed {
			mark = " [installed]"
		}
		label := g.Pack
		if label != "" {
			label = "@" + label
		} else {
			label = strings.Join(g.Stacks, ", ")
		}
		outf("\n%s%s — %s (%s)\n", label, mark, g.Description, g.Reason)
		for _, s := range g.Skills {
			tag := "  "
			if !s.InPack {
				tag = "+ "
			}
			st := ""
			if s.State != "" {
				st = " [" + s.State + "]"
			}
			desc := s.Description
			if len([]rune(desc)) > 80 {
				desc = string([]rune(desc)[:77]) + "..."
			}
			outf("  %s%-34s %3dt%s %s\n", tag, s.Name, s.Tokens, st, desc)
		}
	}
	outf("\n(+ = same stack, not in the pack) · description budget ≈ %d/%d tokens\n", rec.Budget.Total, rec.Budget.Budget)
	if rec.InstallHint != "" {
		outf("install: %s\n", rec.InstallHint)
	}
	return 0
}

func cmdSuggest(a *Args) int {
	d, err := projectDir(a, true)
	if err != nil {
		return fail(err)
	}
	sg := core.SuggestPacks(d)
	if a.Has("json") {
		if sg == nil {
			sg = []core.Suggestion{}
		}
		printJSON(map[string]any{"project": d, "packs": sg})
		return 0
	}
	for _, s := range sg {
		outf("@%-20s (%s)\n", s.Pack, s.Reason)
	}
	if len(sg) > 0 {
		outf("\nFor a short list of skills instead of whole packs: skillman recommend --brief\n")
	}
	return 0
}

func cmdTaxonomy(a *Args) int {
	if a.Has("default") {
		stdout.Write(core.DefaultTaxonomyYAML())
		return 0
	}
	t := core.LoadTaxonomy()
	if a.Has("json") {
		printJSON(map[string]any{"domains": t.Domains, "errors": nzs(t.Errors)})
		return 0
	}
	for _, d := range t.Domains {
		outf("%-16s %s\n", d.ID, d.Title)
		for _, s := range d.Stacks {
			p := ""
			if len(s.Packs) > 0 {
				p = "  @" + strings.Join(s.Packs, " @")
			}
			outf("  %-18s %s%s\n", s.ID, s.Title, p)
		}
	}
	for _, e := range t.Errors {
		errfln("taxonomy: %s", e)
	}
	outf("\ncustomize: skillman taxonomy --default > %s/taxonomy.yaml (keep only what you change)\n", core.LIB)
	return 0
}

// ───────────── project ─────────────

// splitTarget: skill-add compat — a trailing positional that is a path (not a library skill) is the target dir.
func splitTarget(items []string, c string) ([]string, string) {
	if c == "" && len(items) >= 2 {
		last := items[len(items)-1]
		isSkill := core.KEBAB.MatchString(last) && core.IsDir(filepath.Join(core.SKILLS, last))
		if !strings.HasPrefix(last, "@") && !isSkill && (core.IsDir(last) || strings.Contains(last, "/") || last == "." || last == "..") {
			return items[:len(items)-1], last
		}
	}
	if c == "" {
		c = "."
	}
	return items, c
}

// repoSource reports whether an add argument names a GitHub repository rather
// than a library skill, a pack or a project directory.
func repoSource(s string) bool {
	if strings.HasPrefix(s, "@") || core.Exists(s) {
		return false
	}
	_, ok := core.ImportRepo(s)
	return ok || core.IsWellKnownSource(s)
}

func cmdAdd(a *Args) int {
	if len(a.Pos) == 0 {
		return usage("skillman add <skill|@pack>… [dir] [--force] [--dry-run]")
	}
	if repoSource(a.Pos[0]) {
		if len(a.Pos) > 2 || a.Has("force") {
			return usage("skillman add <owner/repo>[@ref] [dir] --skill NAME… [--dry-run] [--allow-risky]")
		}
		target := a.Str("C", "")
		if len(a.Pos) == 2 {
			if target != "" || !core.IsDir(a.Pos[1]) {
				return usage(fmt.Sprintf("%s is not a project directory; choose skills with --skill %s (the project is [dir] or -C dir, not both)", a.Pos[1], a.Pos[1]))
			}
			target = a.Pos[1]
		}
		a.vals["C"] = []string{orDot(target)}
		a.Pos = a.Pos[:1]
		return runImport(a, true)
	}
	for _, f := range []string{"skill", "commit", "allow-risky"} {
		if a.Has(f) {
			return usage("--" + f + " applies to add <owner/repo>; library skills and packs need no source")
		}
	}
	items, target := splitTarget(a.Pos, a.Str("C", ""))
	d, err := core.ResolveProject(target, false)
	if err != nil {
		return fail(err)
	}
	its, err := core.ExpandItems(items)
	if err != nil {
		return fail(err)
	}
	if a.Has("dry-run") {
		preview, err := core.PreviewInstall(d, its, a.Has("force"))
		if err != nil {
			return fail(err)
		}
		if a.Has("json") {
			printJSON(preview)
			return 0
		}
		for _, item := range preview.Skills {
			outf("  %-34s %-16s %3dt  %s\n", item.Name, item.Action, item.Tokens, item.Reason)
			for _, target := range item.Targets {
				outf("    %s · %s · %s · %s\n", target.Path, target.Role, target.Mode, strings.Join(target.Agents, ", "))
			}
		}
		for _, w := range preview.Warnings {
			outf("warning: %s\n", w)
		}
		outf("would add ≈%d description tokens → %d/%d (dry run, nothing changed)\n", preview.AddedTokens, preview.BudgetAfter, preview.Budget)
		if preview.BudgetAfter > preview.Budget {
			outf("warning: over the description token budget\n")
		}
		return 0
	}
	rs, err := core.Install(d, its, a.Has("force"))
	if err != nil {
		return fail(err)
	}
	summary := core.SummarizeInstall(rs)
	if summary.Installed > 0 && !a.Has("json") {
		for _, w := range core.StateWarnings() {
			errfln("warning: %s", w)
		}
	}
	rc := 0
	if !summary.OK() {
		rc = 1
	}
	if a.Has("json") {
		printJSON(map[string]any{"ok": summary.OK(), "results": rs, "summary": summary})
		return rc
	}
	for _, r := range rs {
		if r.OK {
			if strings.HasPrefix(r.Message, "skipped:") {
				outf("- %s: %s\n", r.Name, r.Message)
				continue
			}
			dest := core.Dest(d, r.Name)
			if rel, err := filepath.Rel(mustWd(), dest); err == nil && filepath.IsLocal(rel) {
				dest = rel
			}
			outf("✓ %s: %s → %s (+ .claude/skills)\n", r.Name, r.Message, dest)
		} else {
			fmt.Fprintf(stderr, "✗ %s: %s\n", r.Name, r.Message)
			rc = 1
		}
	}
	return rc
}

func mustWd() string { w, _ := os.Getwd(); return w }

func cmdRemove(a *Args) int {
	if len(a.Pos) == 0 {
		return usage("skillman remove <skill|@pack>… [-C dir]")
	}
	d, err := core.ResolveProject(a.Str("C", "."), false)
	if err != nil {
		return fail(err)
	}
	var all []core.Result
	for _, it := range a.Pos {
		var rs []core.Result
		if strings.HasPrefix(it, "@") {
			rs, err = core.UninstallPack(d, it[1:])
		} else {
			rs, err = core.Uninstall(d, []string{it})
		}
		if err != nil {
			return fail(err)
		}
		all = append(all, rs...)
	}
	return resultsOut(a, all, nil)
}

func cmdStatus(a *Args) int {
	if a.Has("include-global") && !a.Has("agents") {
		return usage("--include-global requires --agents")
	}
	d, err := projectDir(a, true)
	if err != nil {
		return fail(err)
	}
	if a.Has("agents") {
		report, err := core.InspectAgents(d, a.Has("include-global"))
		if err != nil {
			return fail(err)
		}
		if a.Has("json") {
			printJSON(report)
			return 0
		}
		outf("project: %s\n", report.Project)
		for _, agent := range report.Agents {
			outf("\n%s\n", agent.ID)
			for _, root := range agent.Roots {
				outf("  %s root: %s (%s)\n", root.Scope, root.Path, root.State)
				if root.Reason != "" {
					outf("    %s\n", root.Reason)
				}
			}
			for _, skill := range agent.Skills {
				outf("  %-14s %-28s %s\n", skill.State, skill.Name, skill.Path)
				if skill.Reason != "" {
					outf("    %s\n", skill.Reason)
				}
				for _, alias := range skill.Aliases {
					outf("    also at %s\n", alias)
				}
			}
			for _, duplicate := range agent.Duplicates {
				outf("  duplicate %s: %s\n", duplicate.Name, strings.Join(duplicate.Paths, ", "))
			}
		}
		return 0
	}
	st, man, err := core.InspectProject(d)
	if err != nil {
		return fail(err)
	}
	if a.Has("json") {
		printJSON(st)
		return 0
	}
	ps := strings.Join(man.PackNames(), ", ")
	if ps == "" {
		ps = "-"
	}
	outf("project: %s\npacks: %s\n", d, ps)
	for _, r := range st {
		flags := ""
		if r.Pinned {
			flags += "📌"
		}
		if !r.LinkOK && r.State != "missing" {
			flags += " link!"
		}
		// Separate what the team committed from this machine's library.
		switch {
		case r.MatchesManifest == nil:
		case r.Scope == "project":
			flags += " (project skill)"
		case *r.MatchesManifest && r.Library != "same":
			flags += " (matches manifest; library on this machine " + r.Library + ")"
		case !*r.MatchesManifest && r.Library == "same":
			flags += " (differs from manifest; verify fails until update records it)"
		}
		via := strings.Join(r.Packs, ",")
		if via == "" && r.Manual {
			via = "manual"
		}
		outf("  %-10s %-40s %s %s\n", r.State, r.Name, via, flags)
	}
	return 0
}

func cmdDoctor(a *Args) int {
	if a.Has("self") {
		return cmdDoctorSelf(a)
	}
	d, err := projectDir(a, true)
	if err != nil {
		return fail(err)
	}
	res := core.Doctor(d)
	bad := false
	for _, x := range res {
		bad = bad || x.Level == "error"
	}
	if a.Has("json") {
		printJSON(map[string]any{"project": d, "ok": !bad, "checks": res})
	} else {
		icon := map[string]string{"ok": "✓", "warn": "!", "error": "✗"}
		for _, x := range res {
			outf("%s %s\n", icon[x.Level], x.Message)
		}
	}
	if bad {
		return 1
	}
	return 0
}

func cmdVerify(a *Args) int {
	d, err := projectDir(a, true)
	if err != nil {
		return fail(err)
	}
	return resultsOut(a, core.Verify(d), nil)
}

func cmdDiff(a *Args) int {
	if len(a.Pos) != 1 {
		return usage("skillman diff <skill> [-C dir]")
	}
	if err := core.CheckName(a.Pos[0]); err != nil {
		return fail(err)
	}
	d, err := core.ResolveProject(a.Str("C", "."), false)
	if err != nil {
		return fail(err)
	}
	status, _, err := core.InspectProject(d)
	if err != nil {
		return fail(err)
	}
	s, ok := core.StatusMap(status)[a.Pos[0]]
	if !ok {
		s = core.SkillStatus{Name: a.Pos[0], InLibrary: core.IsFile(filepath.Join(core.SKILLS, a.Pos[0], "SKILL.md"))}
	}
	outf("%s\n", strings.TrimSuffix(core.ProjectDiff(d, s), "\n"))
	return 0
}

func cmdUpdate(a *Args) int {
	d, err := core.ResolveProject(a.Str("C", "."), false)
	if err != nil {
		return fail(err)
	}
	if a.Has("dry-run") {
		rs, err := core.PreviewProjectUpdate(d, a.Pos, a.Has("force"))
		return resultsOut(a, rs, err)
	}
	rs, err := core.UpdateProject(d, a.Pos, a.Has("force"))
	return resultsOut(a, rs, err)
}

func cmdUpdateProjects(a *Args) int {
	aff := core.ProjectsAffected(nil)
	if a.Has("dry-run") {
		if a.Has("json") {
			printJSON(map[string]any{"projects": aff})
			return 0
		}
		for _, p := range aff {
			outf("# %s: %s\n", p.Project, strings.Join(p.Skills, ", "))
		}
		return 0
	}
	var all []core.Result
	for _, p := range aff {
		if !a.Has("json") {
			outf("# %s: %s\n", p.Project, strings.Join(p.Skills, ", "))
		}
		rs, err := core.UpdateProject(p.Project, p.Skills, false)
		if err != nil {
			return fail(err)
		}
		for i := range rs {
			rs[i].Name = filepath.Base(p.Project) + "/" + rs[i].Name
		}
		all = append(all, rs...)
	}
	if len(aff) == 0 && !a.Has("json") {
		outf("no registered project has outdated skills\n")
		return 0
	}
	return resultsOut(a, all, nil)
}

func cmdAdopt(a *Args) int {
	d, err := core.ResolveProject(a.Str("C", "."), false)
	if err != nil {
		return fail(err)
	}
	if a.Has("project") {
		rs, err := core.AdoptProject(d, a.Pos)
		return resultsOut(a, rs, err)
	}
	rs, err := core.Adopt(d, a.Pos)
	return resultsOut(a, rs, err)
}

func cmdNew(a *Args) int {
	if len(a.Pos) != 1 {
		return usage("skillman new <skill> [--project] [-C dir] [-d DESC] [--from-file FILE] [--lang en|vi]")
	}
	return newSkill(a, a.Pos[0], a.Has("project"))
}

func cmdPin(a *Args, pin bool) int {
	if len(a.Pos) == 0 {
		return usage("skillman pin|unpin <skills…> [-C dir]")
	}
	d, err := core.ResolveProject(a.Str("C", "."), false)
	if err != nil {
		return fail(err)
	}
	rs, err := core.SetPin(d, a.Pos, pin)
	return resultsOut(a, rs, err)
}

func cmdRepairLinks(a *Args) int {
	d, err := projectDir(a, true)
	if err != nil {
		return fail(err)
	}
	var msgs []string
	switch {
	case a.Str("mode", "") == "copy" || a.Str("mode", "") == "symlink" || a.Str("mode", "") == "off":
		msgs, err = core.ConvertClaudeMode(d, a.Str("mode", ""), a.Has("dry-run"))
	case a.Has("mode") || a.Has("dry-run"):
		return usage("use --mode copy, symlink or off with --dry-run")
	default:
		msgs, err = core.RepairLinks(d)
	}
	if a.Has("json") {
		report := map[string]any{"messages": nzs(msgs)}
		rc := 0
		if err != nil {
			report["error"] = err.Error()
			rc = 1
		}
		printJSON(report)
		return rc
	}
	for _, msg := range msgs {
		outf("%s\n", msg)
	}
	if err != nil {
		errfln("skillman: %v", err)
		return 1
	}
	if len(msgs) == 0 {
		outf("nothing to repair\n")
	}
	return 0
}

func cmdExport(a *Args) int {
	output := a.Str("output", "")
	badFormat := a.Has("format") && a.Str("format", "") != "markdown"
	if len(a.Pos) != 0 || badFormat || (output == "" && (a.Has("output") || a.Has("force"))) {
		return usage("skillman export [-C dir] [--format markdown] [--output file [--force]]")
	}
	project, err := projectDir(a, false)
	if err != nil {
		return fail(err)
	}
	markdown, err := core.ExportMarkdown(project)
	if err != nil {
		return fail(err)
	}
	if output == "" {
		outf("%s", markdown)
		return 0
	}
	if err := core.WriteSkillExport(output, markdown, a.Has("force")); err != nil {
		if os.IsExist(err) {
			return fail(fmt.Errorf("%s already exists (use --force to replace it)", output))
		}
		return fail(err)
	}
	return 0
}

func cmdProjects(a *Args) int {
	ps := core.RegisteredProjects()
	if a.Has("json") {
		printJSON(map[string]any{"projects": nzs(ps)})
		return 0
	}
	for _, p := range ps {
		outf("%s\n", p)
	}
	return 0
}

// ───────────── setup ─────────────

func cmdBootstrap(a *Args) int {
	pack := a.Str("pack", "")
	if pack == "" || len(a.Pos) > 0 {
		return usage("skillman bootstrap --pack <core|web-vue|postgres> [--dry-run] [--allow-risky] [--json]")
	}
	items, err := core.Bootstrap(pack, a.Has("dry-run"), a.Has("allow-risky"))
	if err != nil {
		return fail(err)
	}
	ok := true
	for _, it := range items {
		if it.Status == "failed" || it.Status == "unavailable" {
			ok = false
		}
		if !a.Has("json") {
			source := ""
			if it.Source != nil {
				source = fmt.Sprintf("%s@%s:%s", it.Source.Repo, it.Source.Commit, it.Source.Subpath)
			}
			outf("%-32s %-16s %s %s\n", it.Name, it.Status, source, it.Detail)
		}
	}
	if a.Has("json") {
		printJSON(map[string]any{"pack": pack, "ok": ok, "skills": items, "dry_run": a.Has("dry-run")})
	}
	if !ok {
		return 1
	}
	return 0
}

// initLibrary creates or refreshes the library; say reports each step.
func initLibrary(say func(format string, args ...any)) error {
	for _, d := range []string{core.SKILLS, core.PACKS, core.STAGING} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	copied := 0
	fs.WalkDir(skillman.Assets, "packs", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		dst := filepath.Join(core.PACKS, filepath.Base(p))
		if !core.Lexists(dst) {
			b, _ := skillman.Assets.ReadFile(p)
			if os.WriteFile(dst, b, 0o644) == nil {
				copied++
			}
		}
		return nil
	})
	say("packs: %d new starter pack(s) in %s\n", copied, core.PACKS)
	if rt := filepath.Join(core.STAGING, "repos.txt"); !core.Lexists(rt) {
		b, _ := skillman.Assets.ReadFile("staging/repos.txt")
		os.WriteFile(rt, b, 0o644)
		say("staging/repos.txt: curated upstream list\n")
	}
	sk := filepath.Join(core.SKILLS, core.SelfSkill)
	srcJSON := filepath.Join(sk, "SOURCE.json")
	ours := !core.Lexists(sk) || strings.Contains(readOr(srcJSON), `"shipped_with": "skillman"`)
	if ours {
		b, _ := skillman.Assets.ReadFile("skills/skillman/SKILL.md")
		if readOr(filepath.Join(sk, "SKILL.md")) != string(b) {
			os.MkdirAll(sk, 0o755)
			os.WriteFile(filepath.Join(sk, "SKILL.md"), b, 0o644)
			src := core.NewOMap()
			for _, kv := range [][2]any{{"origin", "local"}, {"repo", nil}, {"subpath", nil}, {"commit", nil}, {"tier", "local"}, {"shipped_with", "skillman"}} {
				src.Set(kv[0].(string), kv[1])
			}
			core.WriteJSON(srcJSON, src)
			say("skill 'skillman' installed in the library (agents: skillman agent-setup)\n")
		}
	}
	if rm := filepath.Join(core.LIB, "README.md"); !core.Lexists(rm) || isLegacyReadme(readOr(rm)) {
		if err := core.AtomicWrite(rm, []byte(libraryReadme)); err == nil {
			say("README.md: current commands (any earlier text stays in the library's git history)\n")
		}
	}
	if gi := filepath.Join(core.LIB, ".gitignore"); !core.Lexists(gi) {
		os.WriteFile(gi, []byte(".cache/\n__pycache__/\n*.pyc\n.claude/\n.mcp.json\n"), 0o644)
	}
	if !core.IsDir(filepath.Join(core.LIB, ".git")) {
		if r := core.Git([]string{"init", "-q"}, core.LIB, 30); r.Code != 0 {
			return fmt.Errorf("git init failed: %s", strings.TrimSpace(r.Stderr))
		}
	}
	// a dangling scripts link left by skillman <= 0.1 (python) installs
	if sl := filepath.Join(core.LIB, "scripts"); core.IsSymlink(sl) && !core.Exists(sl) {
		os.Remove(sl)
		say("removed dangling %s (python scripts are gone; use skillman)\n", sl)
	}
	if _, _, _, err := core.RebuildIndex(true); err != nil {
		return err
	}
	// Give a new library a first commit, so later changes show up as reviewable diffs.
	created, err := core.InitializeLibraryHistory()
	if err != nil {
		errfln("warning: could not initialize library history: %v", err)
	} else if created {
		say("committed the new library\n")
	}
	return nil
}

func cmdInit(a *Args) int {
	if err := initLibrary(outf); err != nil {
		return fail(err)
	}
	outf("library ready at %s (%d skills)\n", core.LIB, len(core.LibraryNames()))
	outf("Set up a project: skillman setup [dir]   (or preview starter sources: skillman bootstrap --pack core --dry-run)\n")
	return 0
}

// libraryReady reports whether init has run: a half-created library (skills/ only,
// from an older import) is refreshed rather than used.
func libraryReady() bool {
	return core.IsDir(core.SKILLS) && core.IsDir(core.PACKS) && core.Exists(filepath.Join(core.STAGING, "repos.txt"))
}

// ensureLibrary runs init quietly the first time a command needs the library.
// Parallel first runs (agents, CI jobs) wait for one init instead of racing git init.
func ensureLibrary() error {
	if libraryReady() {
		return nil
	}
	unlock, err := core.DirLock(core.LIB)
	if err != nil {
		return err
	}
	defer unlock()
	if libraryReady() {
		return nil
	}
	errfln("creating the skill library at %s (first use; set SKILL_LIBRARY to choose another place)", core.LIB)
	return initLibrary(func(string, ...any) {})
}

func readOr(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

func cmdAgentSetup(a *Args) int {
	src := filepath.Join(core.SKILLS, core.SelfSkill)
	if !core.IsFile(filepath.Join(src, "SKILL.md")) && !a.Has("remove") {
		return fail(fmt.Errorf("%s missing: run skillman init first", src))
	}
	home, _ := os.UserHomeDir()
	var targets []string
	if !a.Has("no-claude") {
		targets = append(targets, filepath.Join(home, ".claude", "skills"))
	}
	if !a.Has("no-codex") {
		targets = append(targets, filepath.Join(home, ".agents", "skills"))
	}
	dry := a.Has("dry-run")
	rc := 0
	for _, t := range targets {
		lp := filepath.Join(t, core.SelfSkill)
		if runtime.GOOS == "windows" && !core.IsSymlink(lp) {
			if err := core.SetupSkillCopy(src, lp, a.Has("remove"), dry); err != nil {
				errfln("%s", err)
				rc = 1
			} else {
				outf("%s\n", lp)
			}
			continue
		}
		switch {
		case a.Has("remove"):
			if core.IsSymlink(lp) {
				if dst, _ := os.Readlink(lp); dst == src {
					if !dry {
						os.Remove(lp)
					}
					outf("✓ removed %s\n", lp)
					continue
				}
			}
			outf("- %s: not a skillman link, left alone\n", lp)
		case core.IsSymlink(lp):
			if dst, _ := os.Readlink(lp); dst == src {
				outf("✓ %s already links to %s\n", lp, src)
				continue
			}
			if !dry {
				os.Remove(lp)
				if err := os.Symlink(src, lp); err != nil {
					errfln("✗ %s: %v", lp, err)
					rc = 1
					continue
				}
			}
			outf("✓ relinked %s → %s\n", lp, src)
		case core.Lexists(lp):
			errfln("✗ %s exists and is not a link; leaving it (remove it to let skillman manage it)", lp)
			rc = 1
		default:
			if !dry {
				if err := os.MkdirAll(t, 0o755); err != nil {
					errfln("✗ %s: %v", t, err)
					rc = 1
					continue
				}
				if err := os.Symlink(src, lp); err != nil {
					errfln("✗ %s: %v", lp, err)
					rc = 1
					continue
				}
			}
			outf("✓ linked %s → %s\n", lp, src)
		}
	}
	if dry {
		outf("(dry run, nothing changed)\n")
	}
	return rc
}

// ───────────── skill-add (legacy entry point) ─────────────

func skillAdd(argv []string) int {
	if len(argv) == 0 || wantsHelp(argv) {
		outf(`skill-add — copy skills or whole packs from the cold library into a project.
  skill-add <name|@pack>... [target-dir]   (target-dir defaults to ".")
  skill-add -C <dir> <name|@pack>...       (explicit target dir)
  skill-add --force ...                    (replace an existing, different copy; old copy -> trash)
  skill-add --list | --packs               (list library skills | packs)
  skill-add --suggest [dir]                (suggest packs from the project's stack)
Real copy  -> <dir>/.agents/skills/<name>/   (Codex, OpenCode; commit it)
Rel. link  -> <dir>/.claude/skills/<name> -> ../../.agents/skills/<name>  (Claude Code)
Tracked in <dir>/.agents/skill-manifest.json. Manage with: skillman (TUI) or skillman help
`)
		return 0
	}
	switch argv[0] {
	case "--list", "--all-list":
		if len(argv) != 1 {
			return usage("skill-add --list")
		}
		for _, n := range core.LibraryNames() {
			outf("%s\n", n)
		}
		return 0
	case "--packs":
		return Run("skillman", append([]string{"pack", "list"}, argv[1:]...))
	case "--suggest":
		// Same advice as recommend: a short list of skills, with whole packs as an aside.
		a, err := find("recommend").parse(argv[1:])
		if err != nil {
			return usage(err.Error())
		}
		if a.Has("json") {
			return cmdSuggest(a) // unchanged JSON for scripts: {"project", "packs"}
		}
		a.bools["brief"] = true
		if rc := cmdRecommend(a); rc != 0 {
			return rc
		}
		d, err := projectDir(a, true)
		if err != nil {
			return fail(err)
		}
		var packs []string
		for _, s := range core.SuggestPacks(d) {
			packs = append(packs, "@"+s.Pack)
		}
		if len(packs) > 0 {
			quoted := "'" + strings.ReplaceAll(d, "'", "'\"'\"'") + "'"
			outf("\nwhole packs (every member's description loads in each session): %s\npreview one with: skillman add -C %s %s --dry-run\n", strings.Join(packs, " "), quoted, packs[0])
		}
		return 0
	}
	return Run("skillman", append([]string{"add"}, argv...))
}
