package core

import (
	"path/filepath"
	"slices"
	"strings"
)

// TrustPolicy limits which upstream sources a project installs from, as in the
// project's .agents/skill-manifest.json:
//
//	"trust": {"github_orgs": ["anthropics"], "github_repos": ["acme/skills"]}
//
// Without a "trust" key every source is allowed. Skills without an upstream
// (written locally or project-only) are always allowed.
type TrustPolicy struct {
	GithubOrgs  []string `json:"github_orgs"`
	GithubRepos []string `json:"github_repos"`
	set         bool
}

// Active reports whether the project restricts sources.
func (p TrustPolicy) Active() bool { return p.set }

// Allows reports whether skills from repo (owner/repo) may be installed.
func (p TrustPolicy) Allows(repo string) bool {
	if !p.set || repo == "" {
		return true
	}
	owner, rest, _ := strings.Cut(repo, "/")
	if IsHostRepo(repo) && rest != "" { // gitlab.com/acme/x is owned by gitlab.com/acme; a site host owns itself
		group, _, _ := strings.Cut(rest, "/")
		owner += "/" + group
	}
	match := func(list []string, v string) bool {
		return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, v) })
	}
	return match(p.GithubOrgs, owner) || match(p.GithubRepos, repo)
}

// Trust returns the project's trust policy.
func (m *ManifestData) Trust() TrustPolicy {
	var p TrustPolicy
	if m == nil || m.top == nil || !m.top.Has("trust") {
		return p
	}
	if m.top.Get("trust", &p) {
		p.set = true
	}
	return p
}

// SetTrust replaces the trust policy; an empty one removes the "trust" key.
func (m *ManifestData) SetTrust(p TrustPolicy) {
	if m.top == nil {
		m.top = NewOMap()
		m.top.Set("version", 1)
	}
	if len(p.GithubOrgs) == 0 && len(p.GithubRepos) == 0 {
		m.top.Delete("trust")
		return
	}
	slices.Sort(p.GithubOrgs)
	slices.Sort(p.GithubRepos)
	m.top.Set("trust", map[string]any{"github_orgs": nonNil(p.GithubOrgs), "github_repos": nonNil(p.GithubRepos)})
}

func nonNil(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

// TrustOwner is the owner a trust entry names for repo: "acme" for acme/x,
// "gitlab.com/acme" for gitlab.com/acme/x.
func TrustOwner(repo string) string {
	parts := strings.SplitN(repo, "/", 3)
	if IsHostRepo(repo) && len(parts) > 1 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// untrustedReason explains why the skill at src is refused, or returns "".
func untrustedReason(p TrustPolicy, src string) string {
	if !p.Active() {
		return ""
	}
	repo := getStr(LoadMap(filepath.Join(src, "SOURCE.json")), "repo")
	if p.Allows(repo) {
		return ""
	}
	return sprintf("source %s is not trusted by this project (skillman trust --add %s)", repo, TrustOwner(repo))
}
