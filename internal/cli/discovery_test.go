package cli

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Eval suites and test trees ship mock SKILL.md files; discovery must not offer them.
func TestDiscoverySkipsEvalAndFixtureSkills(t *testing.T) {
	setup(t)
	repo, git := fakeUpstream(t)
	for _, dir := range []string{"plugins/x/evals/mock-skills", "eval", "testdata", "__fixtures__", "benchmarks/suite", "tests"} {
		mkskill(t, filepath.Join(repo, dir), "mock-"+strings.NewReplacer("/", "-", "_", "").Replace(dir), "Mock skill used by an eval")
	}
	git("add", ".")
	git("commit", "-qm", "evals")
	var r importReport
	if rc := runJSON(t, &r, "import", "acme/skills", "--list"); rc != 0 {
		t.Fatalf("import --list: rc=%d %s", rc, r.Error)
	}
	var names []string
	for _, s := range r.Skills {
		names = append(names, s.Name)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "example-skill,second-skill" {
		t.Errorf("discovered %v, want only the two real skills", names)
	}
}

// A directory source such as owner/repo@main/skills lists every skill below it,
// while a skill's own directory still selects just that skill.
func TestDiscoveryUnderSubdirectory(t *testing.T) {
	setup(t)
	repo, git := fakeUpstream(t)
	mkskill(t, filepath.Join(repo, "skills", "example-skill", "evals"), "nested-mock", "Mock inside a skill")
	git("add", ".")
	git("commit", "-qm", "nested mock")
	for src, want := range map[string]string{
		"acme/skills@main/skills":               "example-skill,second-skill",
		"acme/skills@main/skills/example-skill": "example-skill",
		"acme/skills@main/skills/":              "example-skill,second-skill",
	} {
		var r importReport
		if rc := runJSON(t, &r, "import", src, "--list"); rc != 0 {
			t.Fatalf("import %s --list: rc=%d %s", src, rc, r.Error)
		}
		var names []string
		for _, s := range r.Skills {
			names = append(names, s.Name)
		}
		sort.Strings(names)
		if got := strings.Join(names, ","); got != want {
			t.Errorf("%s discovered %s, want %s", src, got, want)
		}
	}
}
