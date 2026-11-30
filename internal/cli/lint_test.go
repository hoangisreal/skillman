package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangisreal/skillman/internal/core"
)

func TestLintScoresAndOverlaps(t *testing.T) {
	_, proj := setup(t)
	skills := filepath.Join(proj, ".claude", "skills")
	for name, desc := range map[string]string{
		"qt-cpp-review": "Review Qt C++ code for ownership, signals, slots, threading and model view mistakes. Use when reviewing Qt C++ changes.",
		"qt-qml-review": "Review Qt QML code for ownership, signals, bindings, threading and model view mistakes. Use when reviewing Qt QML changes.",
		"vague":         "Helps with stuff.",
	} {
		d := filepath.Join(skills, name)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: "+desc+"\n---\n1. one\n2. two\n3. three\n"), 0o644)
	}
	rc, out, _ := run(t, "lint", "-C", proj)
	if rc != 0 || !strings.Contains(out, "qt-cpp-review ↔ qt-qml-review") || !strings.Contains(out, "vague") || !strings.Contains(out, "1 overlapping pairs") {
		t.Errorf("lint: rc=%d\n%s", rc, out)
	}
	var rep core.LintReport
	if rc := runJSON(t, &rep, "lint", "-C", proj, "--min-score", "80"); rc != 1 || len(rep.Skills) != 3 || len(rep.Overlaps) != 1 {
		t.Errorf("lint --min-score 80: rc=%d %+v", rc, rep)
	}
	if rc, _, _ := run(t, "lint", "-C", proj, "--min-score", "101"); rc != 2 {
		t.Errorf("--min-score 101: rc=%d, want usage error", rc)
	}
}
