package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hoangisreal/skillman/internal/core"
)

func cmdAudit(a *Args) int {
	lib := a.Has("library")
	failOn := a.Str("fail-on", "review")
	switch failOn {
	case "review", "error", "never":
	default:
		return usage("--fail-on requires review, error or never")
	}
	format := a.Str("format", "text")
	if a.Has("json") {
		format = "json"
	}
	switch format {
	case "text", "json", "sarif":
	default:
		return usage("--format requires text, json or sarif")
	}
	maxTokens := 0
	if a.Has("max-tokens") {
		if maxTokens = a.Int("max-tokens", 0); maxTokens <= 0 {
			return usage("--max-tokens requires a positive number")
		}
	}
	if len(a.Pos) > 1 || (a.Has("C") && len(a.Pos) > 0) || (lib && (a.Has("C") || len(a.Pos) > 0)) {
		return usage("skillman audit [dir|skill-dir | -C dir | --library]")
	}
	target := ""
	if !lib {
		d, err := projectDir(a, true)
		if err != nil {
			return fail(err)
		}
		target = d
	}
	rep, err := core.Audit(target, lib)
	if err != nil {
		return fail(err)
	}
	root := target
	if lib {
		root = core.LIB
	}
	// SARIF locations are relative to the repository root (%SRCROOT%), also when
	// auditing a subfolder or a single skill.
	sarifRoot := root
	if top, err := core.ResolveProject(root, true); err == nil {
		sarifRoot = top
	}
	if len(rep) == 0 && format != "text" {
		errfln("warning: no agent skills under %s (looked in %s)", root, strings.Join(core.AgentSkillRoots, ", "))
	}
	tokens := 0
	for _, r := range rep {
		tokens += r.Tokens
	}
	rc := 0
	if core.AuditFailed(rep, failOn) {
		rc = 1
	}
	overBudget := maxTokens > 0 && tokens > maxTokens
	if overBudget {
		rc = 1
	}
	switch format {
	case "json":
		printJSON(rep)
		return rc
	case "sarif":
		printJSON(auditSARIF(rep, sarifRoot, tokens, maxTokens))
		return rc
	}
	if len(rep) == 0 {
		outf("no agent skills under %s (looked in %s)\n", root, strings.Join(core.AgentSkillRoots, ", "))
		return rc
	}
	icon := map[string]string{"ok": "✓", "info": "·", "review": "!", "error": "✗"}
	cnt := map[string]int{}
	for _, r := range rep {
		cnt[r.Level]++
		if a.Has("q") && (r.Level == "ok" || r.Level == "info") {
			continue
		}
		ex := ""
		if len(r.Executables) > 0 {
			ex = fmt.Sprintf("  (%d executable files)", len(r.Executables))
		}
		outf("%s %s%s\n", icon[r.Level], relTo(root, r.Path), ex)
		for _, f := range r.Findings {
			switch f.Level {
			case "error":
				outf("    error: %s\n", f.Message)
			case "review":
				loc := f.File
				if f.Line > 0 {
					loc = fmt.Sprintf("%s:%d", f.File, f.Line)
				}
				outf("    review: %s (%s, %s)\n", f.Message, loc, f.Rule)
			}
		}
	}
	var parts []string
	for _, lv := range core.AuditLevels {
		parts = append(parts, fmt.Sprintf("%s=%d", lv, cnt[lv]))
	}
	outf("%d skills: %s · ≈%d description tokens\n", len(rep), strings.Join(parts, ", "), tokens)
	if overBudget {
		outf("✗ description tokens %d exceed --max-tokens %d\n", tokens, maxTokens)
	}
	return rc
}

func relTo(root, p string) string {
	if rel, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return p
}

// Rules that are not text patterns.
var auditMetaRules = []core.Rule{
	{ID: "invalid-skill", Label: "invalid skill", Description: "SKILL.md is missing, its frontmatter is invalid, or its name does not match the folder."},
	{ID: "frontmatter-hooks", Label: "frontmatter registers hooks", Description: "The skill registers hooks, which run commands outside the agent's tool approvals."},
	{ID: "broad-allowed-tools", Label: "broad allowed-tools", Description: "allowed-tools grants unrestricted Bash."},
	{ID: "symlink", Label: "symlink", Description: "A symlink can point the agent at files outside the skill."},
	{ID: "unscanned-file", Label: "file too large to scan", Description: "A text or script file over 2 MB was not scanned."},
	{ID: "hidden-file", Label: "hidden file", Description: "A file in a dot directory, or a dotfile that is a script or tool config (.envrc, .npmrc, shell startup files), which a directory listing hides."},
	{ID: "compiled-file", Label: "compiled or archived code", Description: "Bytecode (.pyc), a native binary or a package archive whose code a reviewer cannot read."},
	{ID: "token-budget", Label: "description token budget exceeded", Description: "The skills' descriptions, loaded in every session, exceed --max-tokens."},
}

// auditSARIF renders the audit as SARIF 2.1.0 for GitHub code scanning. Paths are
// relative to root; info findings (executables) are left out.
func auditSARIF(rep []core.AuditReport, root string, tokens, maxTokens int) map[string]any {
	type obj = map[string]any
	all := append(append([]core.Rule{}, core.Rules...), auditMetaRules...)
	index := map[string]int{}
	rules := []obj{}
	for i, r := range all {
		index[r.ID] = i
		level := "warning"
		if r.ID == "invalid-skill" || r.ID == "token-budget" {
			level = "error"
		}
		rules = append(rules, obj{
			"id": r.ID, "name": r.ID,
			"shortDescription":     obj{"text": r.Label},
			"fullDescription":      obj{"text": r.Description},
			"defaultConfiguration": obj{"level": level},
			"helpUri":              "https://github.com/hoangisreal/skillman/blob/main/docs/ci.md",
		})
	}
	level := map[string]string{"error": "error", "review": "warning"}
	location := func(uri string, line int) []obj {
		pl := obj{"artifactLocation": obj{"uri": uri, "uriBaseId": "%SRCROOT%"}}
		if line > 0 {
			pl["region"] = obj{"startLine": line}
		}
		return []obj{{"physicalLocation": pl}}
	}
	results := []obj{}
	for _, r := range rep {
		dir := relTo(root, r.Path)
		for _, f := range r.Findings {
			lv, ok := level[f.Level]
			if !ok {
				continue
			}
			uri := dir
			if f.File != "." {
				uri = strings.TrimPrefix(dir+"/"+f.File, "./")
			}
			results = append(results, obj{
				"ruleId": f.Rule, "ruleIndex": index[f.Rule], "level": lv,
				"message":   obj{"text": fmt.Sprintf("%s: %s", r.Name, f.Message)},
				"locations": location(uri, f.Line),
			})
		}
	}
	if maxTokens > 0 && tokens > maxTokens && len(rep) > 0 {
		uri := relTo(root, rep[0].Path) + "/SKILL.md"
		if core.IsFile(filepath.Join(root, ".agents", "skill-manifest.json")) {
			uri = ".agents/skill-manifest.json"
		}
		results = append(results, obj{
			"ruleId": "token-budget", "ruleIndex": index["token-budget"], "level": "error",
			"message":   obj{"text": fmt.Sprintf("Skill descriptions add ≈%d tokens to every session, over the limit of %d.", tokens, maxTokens)},
			"locations": location(uri, 0),
		})
	}
	return obj{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs": []obj{{
			"tool": obj{"driver": obj{
				"name": "skillman", "version": Version, "semanticVersion": strings.TrimPrefix(Version, "v"),
				"informationUri": "https://github.com/hoangisreal/skillman", "rules": rules,
			}},
			"results": results,
		}},
	}
}
