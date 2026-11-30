package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hoangisreal/skillman/internal/core"
)

func cmdTrust(a *Args) int {
	d, err := projectDir(a, true)
	if err != nil {
		return fail(err)
	}
	man, _, err := core.LoadProjectManifest(d)
	if err != nil {
		return fail(err)
	}
	p := man.Trust()
	changed := false
	for _, v := range a.List("add") {
		repo, ok := core.ImportRepo(v)
		switch {
		case core.IsHostRepo(v) && strings.Count(strings.Trim(v, "/"), "/") == 1: // gitlab.com/acme
			v = strings.ToLower(strings.Trim(v, "/"))
			if !slices.ContainsFunc(p.GithubOrgs, func(x string) bool { return strings.EqualFold(x, v) }) {
				p.GithubOrgs = append(p.GithubOrgs, v)
			}
		case strings.Contains(v, "/") && ok:
			if !slices.ContainsFunc(p.GithubRepos, func(x string) bool { return strings.EqualFold(x, repo) }) {
				p.GithubRepos = append(p.GithubRepos, repo)
			}
		case core.IsSiteHost(v): // a website that publishes skills at /.well-known/agent-skills/
			v = strings.ToLower(v)
			if !slices.ContainsFunc(p.GithubOrgs, func(x string) bool { return strings.EqualFold(x, v) }) {
				p.GithubOrgs = append(p.GithubOrgs, v)
			}
		case validOwner(v):
			if !slices.ContainsFunc(p.GithubOrgs, func(x string) bool { return strings.EqualFold(x, v) }) {
				p.GithubOrgs = append(p.GithubOrgs, v)
			}
		default:
			return usage(fmt.Sprintf("--add takes a GitHub owner or owner/repo, not %q", v))
		}
		changed = true
	}
	for _, v := range a.List("remove") {
		drop := func(x string) bool { return strings.EqualFold(x, v) }
		p.GithubOrgs = slices.DeleteFunc(p.GithubOrgs, drop)
		p.GithubRepos = slices.DeleteFunc(p.GithubRepos, drop)
		changed = true
	}
	if a.Has("clear") {
		p, changed = core.TrustPolicy{}, true
	}
	if changed {
		man.SetTrust(p)
		if err := core.WriteManifest(d, man); err != nil {
			return fail(err)
		}
		p = man.Trust()
	}
	if a.Has("json") {
		printJSON(map[string]any{"project": d, "active": p.Active(), "github_orgs": nonNilList(p.GithubOrgs), "github_repos": nonNilList(p.GithubRepos)})
		return 0
	}
	if !p.Active() {
		outf("no trust policy in %s: every upstream source is allowed\n", d)
		outf("Restrict it with: skillman trust -C %s --add <owner> [--add <owner/repo>]\n", d)
		return 0
	}
	outf("%s installs upstream skills only from:\n", d)
	for _, o := range p.GithubOrgs {
		outf("  %s/*\n", o)
	}
	for _, r := range p.GithubRepos {
		outf("  %s\n", r)
	}
	if len(p.GithubOrgs)+len(p.GithubRepos) == 0 {
		outf("  (nothing: only local and project-only skills)\n")
	}
	return 0
}

func validOwner(s string) bool {
	_, ok := core.ImportRepo(s + "/x")
	return ok && !strings.Contains(s, "/")
}

func nonNilList(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}
