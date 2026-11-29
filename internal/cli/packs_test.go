package cli

import (
	"io/fs"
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

// Every skill a shipped pack lists must have an upstream source in the shipped
// catalog, or `setup` and `add @pack` cannot fetch it on a new library.
func TestPackSkillsResolveInCatalog(t *testing.T) {
	setup(t)
	if len(core.EmbeddedCatalog) == 0 {
		t.Fatal("no embedded catalog")
	}
	entries, err := fs.ReadDir(skillman.Assets, "packs")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		var pack struct {
			Skills []string `yaml:"skills"`
		}
		b, _ := skillman.Assets.ReadFile("packs/" + e.Name())
		if err := yaml.Unmarshal(b, &pack); err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		found := core.ResolveSources(pack.Skills)
		for _, s := range pack.Skills {
			src, ok := found[s]
			switch {
			case !ok:
				t.Errorf("@%s lists %s, which no catalog repository supplies", strings.TrimSuffix(e.Name(), ".yaml"), s)
			case !src.Licensed:
				t.Errorf("@%s lists %s, which only %s supplies, without a license (imports refuse it)", strings.TrimSuffix(e.Name(), ".yaml"), s, src.Repo)
			}
		}
	}
}
