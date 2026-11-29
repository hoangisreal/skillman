package core

import (
	"path/filepath"
	"strings"
)

// Setup installs a project's packs in one pass: skills already in the library are
// copied, missing ones are imported from the source the catalog pins (through the
// same license and audit gates as `import`), and the rest are reported.

// SetupSkill is one pack skill and what setup does with it.
type SetupSkill struct {
	Name string `json:"name"`
	Pack string `json:"pack"`
	// Action: present (already in the project), install (from the library),
	// import (fetch from Source, then install), unavailable (no known source).
	Action string         `json:"action"`
	Source *CatalogSource `json:"source,omitempty"`
	Tokens int            `json:"tokens"`
	// Estimated is set when Tokens come from the catalog's shortened description.
	Estimated bool   `json:"estimated,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

// SetupPlan is what `skillman setup` would do for a project.
type SetupPlan struct {
	Project     string       `json:"project"`
	Packs       []Suggestion `json:"packs"`
	Skills      []SetupSkill `json:"skills"`
	AddedTokens int          `json:"added_tokens"`
	BudgetAfter int          `json:"budget_after"`
	Budget      int          `json:"budget"`
}

// Counts returns how many skills take each action.
func (p SetupPlan) Counts() map[string]int {
	n := map[string]int{}
	for _, s := range p.Skills {
		n[s.Action]++
	}
	return n
}

// PlanSetup plans the given packs, or the packs detected from the project's files.
func PlanSetup(project string, packs []string) (SetupPlan, error) {
	plan := SetupPlan{Project: project, Packs: []Suggestion{}, Skills: []SetupSkill{}}
	if len(packs) == 0 {
		plan.Packs = append(plan.Packs, SuggestPacks(project)...)
	} else {
		for _, p := range packs {
			plan.Packs = append(plan.Packs, Suggestion{Pack: strings.TrimPrefix(p, "@"), Reason: "requested"})
		}
	}
	man, _, err := LoadProjectManifest(project)
	if err != nil {
		return plan, err
	}
	inLibrary := map[string]bool{}
	for _, n := range LibraryNames() {
		inLibrary[n] = true
	}
	seen := map[string]bool{}
	var wanted []SetupSkill
	for _, sg := range plan.Packs {
		if sg.Pack == "" {
			continue // a detected stack without a curated pack
		}
		names, err := ExpandPack(sg.Pack)
		if err != nil {
			return plan, err
		}
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				wanted = append(wanted, SetupSkill{Name: n, Pack: sg.Pack})
			}
		}
	}
	var missing []string
	for _, s := range wanted {
		if _, ok := man.Skills[s.Name]; !ok && !inLibrary[s.Name] {
			missing = append(missing, s.Name)
		}
	}
	sources := ResolveSources(missing)
	for _, s := range wanted {
		_, installed := man.Skills[s.Name]
		switch {
		case installed:
			s.Action = "present"
		case inLibrary[s.Name]:
			s.Action, s.Tokens = "install", SkillTokens(filepath.Join(SKILLS, s.Name))
		default:
			if src, ok := sources[s.Name]; ok && !man.Trust().Allows(src.Repo) {
				s.Action, s.Source = "unavailable", &src
				s.Detail = "source " + src.Repo + " is not trusted by this project (skillman trust)"
			} else if ok && src.Licensed {
				s.Action, s.Source = "import", &src
				s.Tokens, s.Estimated = DescriptionTokens(s.Name, src.Description), true
			} else if ok {
				s.Action, s.Source = "unavailable", &src
				s.Detail = "no license at " + src.Repo + "; imports need one (skillman import refuses it too)"
			} else {
				s.Action, s.Detail = "unavailable", "no curated upstream source; see skillman upstream candidates "+s.Name
			}
		}
		plan.AddedTokens += s.Tokens
		plan.Skills = append(plan.Skills, s)
	}
	b := TokenBudgetOf(project)
	plan.Budget, plan.BudgetAfter = b.Budget, b.Total+plan.AddedTokens
	return plan, nil
}

// ApplySetup imports the planned upstream skills, grouped by repository and
// commit, then installs every planned skill that reached the library. progress
// is called before each repository is fetched.
func ApplySetup(plan SetupPlan, allowRisky bool, progress func(repo string)) ([]LibraryImport, []Result, error) {
	type key struct{ repo, commit string }
	var order []key
	groups := map[key][]SetupSkill{}
	for _, s := range plan.Skills {
		if s.Action == "import" {
			k := key{s.Source.Repo, s.Source.Commit}
			if _, ok := groups[k]; !ok {
				order = append(order, k)
			}
			groups[k] = append(groups[k], s)
		}
	}
	imports := []LibraryImport{}
	ready := map[string]bool{}
	for _, k := range order {
		if progress != nil {
			progress(k.repo)
		}
		fail := func(msg string) {
			for _, s := range groups[k] {
				imports = append(imports, LibraryImport{ImportSkill: ImportSkill{Name: s.Name, Path: s.Source.Path}, Action: "failed", Detail: msg})
			}
		}
		// The catalog names each folder at the pinned commit, so skip listing the
		// repository (a large one has hundreds of SKILL.md files). Materialize fetches
		// the commit and fails cleanly when a folder is gone; the pack name wins over
		// the upstream one (review-pr is the code-review folder).
		var selected []ImportSkill
		for _, s := range groups[k] {
			selected = append(selected, ImportSkill{Name: s.Name, Path: s.Source.Path, Description: s.Source.Description})
		}
		src := ImportSource{Repo: k.repo, Commit: k.commit, Subpath: ".", Skills: selected}
		out, _, err := ImportToLibrary(src, selected, false, allowRisky, "")
		if err != nil {
			fail(err.Error())
			continue
		}
		for _, li := range out {
			if li.Action == "imported" || li.Action == "reused" {
				ready[li.Name] = true
			}
		}
		imports = append(imports, out...)
	}
	var items []Item
	for _, s := range plan.Skills {
		if s.Action == "install" || ready[s.Name] {
			items = append(items, Item{Name: s.Name, Manual: false, Pack: s.Pack})
		}
	}
	if len(items) == 0 {
		return imports, nil, nil
	}
	rs, err := Install(plan.Project, items, false)
	return imports, rs, err
}
