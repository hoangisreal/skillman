package core

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"sync"
)

// The upstream catalog lists the skills that each curated repository offered at a
// pinned commit. A copy ships in the binary, so a new library can recommend and
// import upstream skills without first cloning every repository in repos.txt.
// `skillman upstream verify` writes a fresher staging/candidates.json, which wins.

// Catalog is the on-disk and embedded catalog format.
type Catalog struct {
	Generated string       `json:"generated"`
	Repos     []RepoResult `json:"repos"`
}

// EmbeddedCatalog is the catalog shipped in the binary (set by the cli package).
var EmbeddedCatalog []byte

var (
	embeddedOnce sync.Once
	embedded     []RepoResult
)

func embeddedRepos() []RepoResult {
	embeddedOnce.Do(func() {
		var c Catalog
		if len(EmbeddedCatalog) > 0 && json.Unmarshal(EmbeddedCatalog, &c) == nil {
			embedded = c.Repos
		}
	})
	return embedded
}

// CatalogRepos returns the library's own verify results when present, else the shipped catalog.
func CatalogRepos() (repos []RepoResult, local bool) {
	var rs []RepoResult
	if LoadJSON(filepath.Join(STAGING, "candidates.json"), &rs); len(rs) > 0 {
		return rs, true
	}
	return embeddedRepos(), false
}

// CatalogCandidates lists upstream candidates for read-only use (hints, setup):
// the library's CANDIDATES.md when it exists, else the shipped catalog (Line -1).
func CatalogCandidates() []Candidate {
	if cs := ReadCandidates(); len(cs) > 0 {
		return cs
	}
	var out []Candidate
	for _, r := range embeddedRepos() {
		for _, s := range r.Skills {
			out = append(out, Candidate{Line: -1, Repo: r.Repo, Name: s.Name, Path: s.Path, Description: s.Description})
		}
	}
	return out
}

// CatalogSource is where a skill can be imported from.
type CatalogSource struct {
	Name        string `json:"name"`
	Repo        string `json:"repo"`
	Commit      string `json:"commit"`
	Path        string `json:"path"`
	Tier        string `json:"tier"`
	Description string `json:"description,omitempty"`
	Lines       int    `json:"lines,omitempty"`
	Licensed    bool   `json:"licensed"` // a license at the repository root or in the skill folder
	HasHooks    bool   `json:"has_hooks,omitempty"`
	Starter     bool   `json:"starter,omitempty"` // a curated bootstrap pin
	// UpstreamName is the skill's name in its repository when a curated pin installs
	// it under another one (review-pr is code-review).
	UpstreamName string `json:"upstream_name,omitempty"`
}

// ResolveSources picks one upstream source per skill name. Curated starter pins
// come first; otherwise a repository with a license file, then an official one,
// then repos.txt order, as `upstream tick --pack` does.
func ResolveSources(names []string) map[string]CatalogSource {
	out := map[string]CatalogSource{}
	starters := starterSources()
	repos, _ := CatalogRepos()
	type cand struct {
		CatalogSource
		order int
	}
	byName := map[string][]cand{}
	byPath := map[string]cand{} // repo + "/" + path; a starter may rename a skill (review-pr)
	for i, r := range repos {
		if r.Commit == "" {
			continue
		}
		for _, s := range r.Skills {
			c := cand{CatalogSource{s.Name, r.Repo, r.Commit, s.Path, r.Tier, s.Description, s.Lines, len(r.Licenses) > 0 || s.License, s.HasHooks, false, ""}, i}
			byName[s.Name] = append(byName[s.Name], c)
			byPath[r.Repo+"/"+s.Path] = c
		}
	}
	for _, n := range dedup(names) {
		if st, ok := starters[n]; ok {
			out[n] = CatalogSource{Name: n, Repo: st.Repo, Commit: st.Commit, Path: st.Subpath, Tier: st.Tier, Starter: true, Licensed: true}
			if c, ok := byPath[st.Repo+"/"+st.Subpath]; ok {
				out[n] = CatalogSource{n, st.Repo, st.Commit, st.Subpath, st.Tier, c.Description, c.Lines, c.Licensed, c.HasHooks, true, ""}
				if c.Name != n {
					src := out[n]
					src.UpstreamName = c.Name
					out[n] = src
				}
			}
			continue
		}
		cs := byName[n]
		if len(cs) == 0 {
			continue
		}
		sort.SliceStable(cs, func(i, j int) bool {
			a, b := cs[i], cs[j]
			if a.Licensed != b.Licensed {
				return a.Licensed
			}
			if (a.Tier == "official") != (b.Tier == "official") {
				return a.Tier == "official"
			}
			return a.order < b.order
		})
		out[n] = cs[0].CatalogSource
	}
	return out
}

// WriteCatalog stores verify results as a catalog: only repositories with a commit and
// skills, without fields that describe one library (collisions, timings, errors).
func WriteCatalog(results []RepoResult, path string) error {
	c := Catalog{Generated: Now(), Repos: []RepoResult{}}
	for _, r := range results {
		if r.Commit == "" || len(r.Skills) == 0 {
			continue
		}
		r.Seconds, r.Error = 0, ""
		skills := make([]CandSkill, len(r.Skills))
		for i, s := range r.Skills {
			s.Collides = false
			skills[i] = s
		}
		r.Skills = skills
		c.Repos = append(c.Repos, r)
	}
	b, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	return AtomicWrite(path, append(b, '\n'))
}
