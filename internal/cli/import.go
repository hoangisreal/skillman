package cli

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hoangisreal/skillman/internal/core"
)

type importReport struct {
	core.ImportSource
	Project string `json:"project,omitempty"`
	// With a project: description tokens the selection adds and the budget after it.
	AddedTokens int                  `json:"added_tokens,omitempty"`
	BudgetAfter int                  `json:"budget_after,omitempty"`
	Budget      int                  `json:"budget,omitempty"`
	Library     []core.LibraryImport `json:"library,omitempty"`
	Install     []core.Result        `json:"install,omitempty"`
	ApplyArgs   []string             `json:"apply_args,omitempty"`
	RetryArgs   []string             `json:"retry_args,omitempty"`
	Error       string               `json:"error,omitempty"`
}

func (r importReport) output(a *Args, err error) int {
	if err != nil {
		r.Error = err.Error()
	}
	if a.Has("json") {
		printJSON(r)
	} else {
		if r.Commit != "" {
			outf("%s @ %s\n", r.Repo, r.Commit)
		} else if r.Index != "" {
			outf("%s (%s)\n", r.Repo, r.Index)
		}
		for _, s := range r.Skipped {
			outf("  skipped  %s\n", s)
		}
		if r.Project != "" {
			outf("Project %s\n", r.Project)
		}
		if len(r.Library) == 0 {
			for _, s := range r.Skills {
				outf("  %s (%s)  %s\n", s.Name, s.Path, s.Description)
			}
		}
		for _, s := range r.Library {
			outf("  library  %s  %s (%s)  %s\n", s.Action, s.Name, s.Path, s.Detail)
			if s.License != "" || s.Audit != "" {
				outf("           license: %s · audit: %s\n", orDash(s.License), orDash(s.Audit))
			}
		}
		for _, s := range r.Install {
			outf("  project  %s  %s\n", s.Name, s.Message)
		}
		if r.Budget > 0 {
			outf("≈%d added description tokens → %d/%d\n", r.AddedTokens, r.BudgetAfter, r.Budget)
			if r.BudgetAfter > r.Budget {
				outf("warning: over the description token budget\n")
			}
		}
		if len(r.RetryArgs) > 0 {
			outf("retry args: ")
			printJSON(r.RetryArgs)
		}
		if err != nil {
			errfln("%s", err)
		}
	}
	if err != nil {
		return 1
	}
	for _, s := range r.Library {
		if s.Action == "failed" {
			return 1
		}
	}
	for _, s := range r.Install {
		if !s.OK {
			return 1
		}
	}
	return 0
}

func cmdImport(a *Args) int { return runImport(a, false) }

// runImport imports into the library and, with -C, installs into the project.
// viaAdd is `skillman add <owner/repo>`, which always has a project.
func runImport(a *Args, viaAdd bool) int {
	var r importReport
	if len(a.Pos) != 1 {
		return usage("import <owner/repo, GitHub URL or https://site> [--list | --skill name ...] [--digest name=sha256:…] [-C project] [--dry-run] [--json]")
	}
	if a.Has("skill") && len(a.List("skill")) == 0 {
		return usage("--skill requires a name")
	}
	if repo, ok := core.ImportRepo(a.Pos[0]); ok && !core.HasClone(repo) {
		errfln("cloning %s (the first clone of a large repository can take minutes)…", repo)
	}
	src, err := core.DiscoverImport(a.Pos[0], a.Str("commit", ""))
	r.ImportSource = src
	if err != nil || a.Has("list") {
		return r.output(a, err)
	}
	selected, err := src.Select(a.List("skill"))
	if err != nil || len(selected) == 0 {
		rc := r.output(a, err)
		if err == nil && viaAdd {
			errfln("%s has %d skills; choose with: skillman add %s --skill <name> [--skill <name>…]", src.Repo, len(src.Skills), a.Pos[0])
			return 2
		}
		return rc
	}
	r.Skills = selected
	if err := checkDigests(src, selected, a.List("digest")); err != nil {
		return r.output(a, err)
	}
	// Keep directory scoping on replay, even if a branch is renamed or deleted.
	pinnedSource := src.Repo
	if src.Subpath != "." {
		u := url.URL{Scheme: "https", Host: "github.com", Path: "/" + src.Repo + "/tree/" + src.Commit + "/" + src.Subpath}
		if core.IsHostRepo(src.Repo) {
			host, p, _ := strings.Cut(src.Repo, "/")
			u = url.URL{Scheme: "https", Host: host, Path: "/" + p + "/-/tree/" + src.Commit + "/" + src.Subpath}
		}
		pinnedSource = u.String()
	}
	apply := []string{"import", pinnedSource, "--commit", src.Commit}
	if src.Index != "" {
		// A website pins each skill by digest; a changed artifact is refused on replay.
		apply = []string{"import", src.Index}
	}
	for _, s := range selected {
		apply = append(apply, "--skill", s.Name)
		if s.Digest != "" {
			apply = append(apply, "--digest", s.Name+"="+s.Digest)
		}
	}
	if a.Has("C") {
		target := a.Str("C", "")
		r.Project, err = core.ResolveProject(target, false)
		if err != nil {
			r.Project, _ = filepath.Abs(target)
			return r.output(a, err)
		}
		apply = append(apply, "-C", r.Project)
	}
	if a.Has("allow-risky") {
		apply = append(apply, "--allow-risky")
	}
	if a.Has("json") {
		apply = append(apply, "--json")
	}
	dry := a.Has("dry-run")
	if r.Project != "" {
		if man, _, err := core.LoadProjectManifest(r.Project); err == nil && !man.Trust().Allows(src.Repo) {
			return r.output(a, fmt.Errorf("%s is not trusted by %s; allow it with: skillman trust -C %s --add %s", src.Repo, r.Project, r.Project, core.TrustOwner(src.Repo)))
		}
	}
	r.Library, r.Install, err = core.ImportToLibrary(src, selected, dry, a.Has("allow-risky"), r.Project)
	if err != nil {
		return r.output(a, err)
	}
	if r.Project != "" {
		budget := core.TokenBudgetOf(r.Project)
		man, _, _ := core.LoadProjectManifest(r.Project)
		for _, s := range r.Library {
			if _, installed := man.Skills[s.Name]; s.Action != "failed" && !installed {
				r.AddedTokens += s.Tokens
			}
		}
		r.Budget, r.BudgetAfter = budget.Budget, budget.Total+r.AddedTokens
	}
	var items []core.Item
	for _, s := range r.Library {
		if s.Action != "failed" {
			items = append(items, core.Item{Name: s.Name, Manual: true})
		}
	}
	if dry {
		if len(items) == len(selected) {
			r.ApplyArgs = apply
		}
		for _, plan := range r.Install {
			if !plan.OK {
				r.ApplyArgs = nil
			}
		}
		return r.output(a, nil)
	}
	if r.Project == "" || len(items) == 0 {
		return r.output(a, nil)
	}
	r.Install, err = core.Install(r.Project, items, false)
	retry := []string{"add", "-C", r.Project}
	if err != nil {
		r.Install = nil // A manifest write error rolls back all copies in this call.
		for _, it := range items {
			r.Install = append(r.Install, core.Result{Name: it.Name, OK: false, Message: err.Error()})
			retry = append(retry, it.Name)
		}
	} else {
		for _, s := range r.Install {
			if !s.OK {
				retry = append(retry, s.Name)
			}
		}
	}
	if len(retry) > 3 {
		r.RetryArgs = retry
	}
	if err != nil {
		err = fmt.Errorf("project installation: %w", err)
	}
	return r.output(a, err)
}

// checkDigests refuses a website import whose index now lists a different
// artifact digest than the --digest name=sha256:… pins of a reviewed plan.
func checkDigests(src core.ImportSource, selected []core.ImportSkill, pins []string) error {
	if len(pins) > 0 && src.Index == "" {
		return fmt.Errorf("--digest applies to website sources; Git sources pin with --commit")
	}
	for _, pin := range pins {
		name, want, ok := strings.Cut(pin, "=")
		if !ok || name == "" || want == "" {
			return fmt.Errorf("--digest takes name=sha256:<hex>, got %q", pin)
		}
		i := slices.IndexFunc(selected, func(s core.ImportSkill) bool { return s.Name == name })
		if i < 0 {
			return fmt.Errorf("--digest names %s, which is not selected with --skill", name)
		}
		if got := selected[i].Digest; got != want {
			return fmt.Errorf("%s changed since it was reviewed: %s now lists %s, expected %s (not imported)", name, src.Index, got, want)
		}
	}
	return nil
}
