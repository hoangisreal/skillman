package core

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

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

// Next.js, auth and Stripe dependencies suggest the matching packs; a plain
// React app or a word like "stripes" in a README does not.
func TestSuggestNextAuthPayments(t *testing.T) {
	all := map[string]bool{"nextjs": true, "auth": true, "payments": true}
	for files, want := range map[[2]string]string{
		{"package.json", `{"dependencies": {"next": "15.0.0", "@auth0/nextjs-auth0": "4", "stripe": "17"}}`}: "auth,nextjs,payments",
		{"package.json", `{"dependencies": {"react": "19", "next-themes": "1"}}`}:                            "",
		{"requirements.txt", "auth0-python==4.7\nstripe>=10\n"}:                                              "auth,payments",
		{"go.mod", "module x\nrequire github.com/stripe/stripe-go/v82 v82.0.0\n"}:                            "payments",
		{"README.md", "stripes and checkout"}:                                                                "",
	} {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, files[0]), []byte(files[1]), 0o644); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range projectSignals(d, all) {
			if s.Pack != "" {
				got = append(got, s.Pack)
			}
		}
		sort.Strings(got)
		if strings.Join(got, ",") != want {
			t.Errorf("%s %q suggested %v, want %s", files[0], files[1], got, want)
		}
	}
}
