package core

import "testing"

func TestSkipSkillFolder(t *testing.T) {
	for folder, want := range map[string]bool{
		".":                            false,
		"skills/pdf":                   false,
		"plugins/a/skills/review":      false,
		"evals/mock-skills/good-skill": true,
		"x/eval/case":                  true,
		"pkg/testdata/s":               true,
		"src/__fixtures__/s":           true,
		"benchmarks/s":                 true,
		"node_modules/p/skills/s":      true,
		"examples/demo":                true,
	} {
		if got := skipSkillFolder(folder); got != want {
			t.Errorf("skipSkillFolder(%q) = %v, want %v", folder, got, want)
		}
	}
}
