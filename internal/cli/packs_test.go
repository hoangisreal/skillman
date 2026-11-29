package cli

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/hoangisreal/skillman"
	"github.com/hoangisreal/skillman/internal/core"
)

// Every pack that stack detection or the taxonomy points at must ship in packs/,
// or `init` leaves the stack undetected and `add @pack` fails.
func TestReferencedPacksShip(t *testing.T) {
	ships := func(p string) bool {
		_, err := skillman.Assets.ReadFile("packs/" + p + ".yaml")
		return err == nil
	}
	for _, r := range core.SuggestRules {
		if !ships(r.Pack) {
			t.Errorf("stack rule for %v points at missing packs/%s.yaml", r.Globs, r.Pack)
		}
	}
	var tax core.Taxonomy
	if err := yaml.Unmarshal(core.DefaultTaxonomyYAML(), &tax); err != nil {
		t.Fatal(err)
	}
	for _, d := range tax.Domains {
		for _, s := range d.Stacks {
			for _, p := range s.Packs {
				if !ships(p) {
					t.Errorf("taxonomy stack %s points at missing packs/%s.yaml", s.ID, p)
				}
			}
		}
	}
}

func TestPackListAllShowsVendorPacks(t *testing.T) {
	setup(t)
	for _, flag := range []string{"--all", "--vendor"} {
		if rc, out, _ := run(t, "pack", "list", flag); rc != 0 || strings.Contains(out, "vendor packs hidden") {
			t.Errorf("pack list %s: rc=%d, still says vendor packs are hidden:\n%s", flag, rc, out)
		}
	}
	if _, out, _ := run(t, "pack", "list"); !strings.Contains(out, "vendor packs hidden") {
		t.Errorf("pack list without flags lost the hint:\n%s", out)
	}
}
