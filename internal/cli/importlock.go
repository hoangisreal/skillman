package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hoangisreal/skillman/internal/core"
)

type lockItem struct {
	core.LockSkill
	Resolved string `json:"resolved_commit,omitempty"`
	Library  string `json:"library,omitempty"` // import action: imported, reused, would_import, failed, skipped
	Project  string `json:"project,omitempty"` // adopted, installed, … or the dry-run plan
	Detail   string `json:"detail,omitempty"`
}

type lockReport struct {
	File    string     `json:"file"`
	Project string     `json:"project"`
	DryRun  bool       `json:"dry_run"`
	Skills  []lockItem `json:"skills"`
}

// cmdImportLock moves a project managed by `npx skills` or dotagents to skillman:
// each pinned skill is imported into the library (license and audit gates apply),
// then the existing project copy is adopted, or the skill is installed.
func cmdImportLock(a *Args) int {
	if len(a.Pos) > 1 {
		return usage("skillman import-lock [skills-lock.json|agents.lock] [-C dir] [--dry-run] [--allow-risky] [--json]")
	}
	d, err := projectDir(a, false)
	if err != nil {
		return fail(err)
	}
	file := ""
	if len(a.Pos) == 1 {
		file = a.Pos[0]
	} else {
		for _, f := range core.LockFiles {
			if core.IsFile(filepath.Join(d, f)) {
				file = filepath.Join(d, f)
				break
			}
		}
		if file == "" {
			return fail(fmt.Errorf("no %s in %s", strings.Join(core.LockFiles, " or "), d))
		}
	}
	entries, err := core.ReadLock(file)
	if err != nil {
		return fail(err)
	}
	man, _, err := core.LoadProjectManifest(d)
	if err != nil {
		return fail(err)
	}
	dry := a.Has("dry-run")
	rep := lockReport{File: file, Project: d, DryRun: dry, Skills: []lockItem{}}
	type group struct {
		repo, rev string
		idx       []int
	}
	var groups []*group
	byKey := map[string]*group{}
	for _, e := range entries {
		it := lockItem{LockSkill: e}
		if e.Skip == "" && !man.Trust().Allows(e.Repo) {
			it.Skip = "source " + e.Repo + " is not trusted by this project (skillman trust)"
		}
		if it.Skip != "" {
			it.Library = "skipped"
		}
		rep.Skills = append(rep.Skills, it)
		if it.Skip != "" {
			continue
		}
		rev := e.Commit
		if rev == "" {
			rev = e.Ref
		}
		key := e.Repo + "@" + rev
		g := byKey[key]
		if g == nil {
			g = &group{repo: e.Repo, rev: rev}
			byKey[key] = g
			groups = append(groups, g)
		}
		g.idx = append(g.idx, len(rep.Skills)-1)
	}
	var adopt []string
	var install []core.Item
	for _, g := range groups {
		source := g.repo
		if g.rev != "" {
			source += "@" + g.rev
		}
		setAll := func(action, detail string) {
			for _, i := range g.idx {
				rep.Skills[i].Library, rep.Skills[i].Detail = action, detail
			}
		}
		if !a.Has("json") {
			errfln("fetching %s …", source)
		}
		src, err := core.DiscoverImport(source, "")
		if err != nil {
			setAll("failed", err.Error())
			continue
		}
		var selected []core.ImportSkill
		for _, i := range g.idx {
			it := &rep.Skills[i]
			it.Resolved = src.Commit
			want := it.Name
			if it.Upstream != "" {
				want = it.Upstream
			}
			found := false
			for _, s := range src.Skills {
				if (it.Path != "" && s.Path == it.Path) || (it.Path == "" && s.Name == want) {
					s.Name = it.Name // install under the name the project already uses
					selected, found = append(selected, s), true
					break
				}
			}
			if !found {
				it.Library, it.Detail = "failed", "not found in "+source
			} else if g.rev == "" {
				it.Detail = "the lock file pins no commit; using " + src.Repo + "@" + src.Commit[:12]
			}
		}
		if len(selected) == 0 {
			continue
		}
		out, plans, err := core.ImportToLibrary(src, selected, dry, a.Has("allow-risky"), d)
		if err != nil {
			setAll("failed", err.Error())
			continue
		}
		plan := map[string]core.Result{}
		for _, p := range plans {
			plan[p.Name] = p
		}
		for _, li := range out {
			for _, i := range g.idx {
				it := &rep.Skills[i]
				if it.Name != li.Name {
					continue
				}
				it.Library = li.Action
				if li.Detail != "" {
					it.Detail = strings.TrimSpace(it.Detail + " " + li.Detail)
				}
				if p, ok := plan[li.Name]; ok {
					it.Project = p.Message
				}
				if li.Action == "imported" || li.Action == "reused" || li.Action == "would_import" {
					_, tracked := man.Skills[li.Name]
					existing := !tracked && core.Exists(core.Dest(d, li.Name))
					switch {
					case dry && existing:
						it.Project = "would adopt the existing copy"
					case dry:
						if it.Project == "" {
							it.Project = "would install"
						}
					case li.Action == "would_import":
					case existing:
						adopt = append(adopt, li.Name)
					default:
						install = append(install, core.Item{Name: li.Name, Manual: true})
					}
				}
			}
		}
	}
	results := map[string]core.Result{}
	if len(adopt) > 0 {
		rs, err := core.Adopt(d, adopt)
		if err != nil {
			return fail(err)
		}
		for _, r := range rs {
			results[r.Name] = r
		}
	}
	if len(install) > 0 {
		rs, err := core.Install(d, install, false)
		if err != nil {
			return fail(err)
		}
		for _, r := range rs {
			results[r.Name] = r
		}
	}
	rc := 0
	for i := range rep.Skills {
		it := &rep.Skills[i]
		if r, ok := results[it.Name]; ok {
			it.Project = r.Message
			if !r.OK {
				rc = 1
			}
		}
		if it.Library == "failed" {
			rc = 1
		}
	}
	if a.Has("json") {
		printJSON(rep)
		return rc
	}
	outf("%s → %s\n", file, d)
	for _, it := range rep.Skills {
		where := it.Repo
		if it.Resolved != "" {
			where += "@" + it.Resolved[:12]
		}
		msg := it.Skip
		if msg == "" {
			msg = strings.TrimSpace(it.Project + " " + it.Detail)
		}
		outf("  %-30s %-13s %s  %s\n", it.Name, it.Library, where, msg)
	}
	if dry {
		outf("dry run: nothing changed; run without --dry-run to import and adopt\n")
	}
	return rc
}
