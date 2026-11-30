package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, root, name, desc, body string) string {
	t.Helper()
	d := filepath.Join(root, name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	text := "---\nname: " + name + "\ndescription: " + desc + "\n---\n" + body
	if err := os.WriteFile(filepath.Join(d, "SKILL.md"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return d
}

func checks(r QualityReport) string {
	var out []string
	for _, i := range r.Issues {
		out = append(out, i.Check)
	}
	return strings.Join(out, ",")
}

func TestSkillQuality(t *testing.T) {
	root := t.TempDir()
	body := "# Steps\n\n1. Read [the guide](references/guide.md).\n2. Run the checks.\n3. Report.\n"
	good := writeSkill(t, root, "pdf-forms", "Fill and flatten PDF forms with pypdf. Use when the user asks to fill a PDF form, read form fields or flatten a PDF.", body)
	os.MkdirAll(filepath.Join(good, "references"), 0o755)
	os.WriteFile(filepath.Join(good, "references", "guide.md"), []byte("x"), 0o644)
	if r := SkillQuality(good, "pdf-forms"); r.Score != 100 || len(r.Issues) != 0 {
		t.Errorf("good skill: %d %v", r.Score, r.Issues)
	}
	for _, c := range []struct{ name, desc, body, want string }{
		{"short", "PDF helper.", body, "description-short,no-trigger,broken-link"},
		{"what-only", "Reads, creates, merges and splits PDF files with pypdf and pdfplumber and checks the page layout.", "a\nb\nc\n", "no-trigger"},
		{"first", "I can help you fill PDF forms. Use when a PDF form must be filled in or flattened.", "a\nb\nc\n", "first-person"},
		{"empty-body", "Fill PDF forms with pypdf. Use when the user asks to fill a PDF form or read its fields.", "\n", "body-empty"},
		{"scoped", "Vue SFCs, reactivity, props and watchers. Use only for this technology and the requested task.", "a\nb\nc\n", ""},
		{"long-body", "Fill PDF forms with pypdf. Use when the user asks to fill a PDF form or read its fields.", strings.Repeat("line\n", 600), "body-long"},
	} {
		d := writeSkill(t, root, c.name, c.desc, c.body)
		if got := checks(SkillQuality(d, c.name)); got != c.want {
			t.Errorf("%s: checks %q, want %q", c.name, got, c.want)
		}
	}
	if r := SkillQuality(writeSkill(t, root, "Bad_Name", "x", ""), "Bad_Name"); r.Score > 60 || !strings.Contains(checks(r), "invalid") {
		t.Errorf("invalid skill scored %d: %v", r.Score, r.Issues)
	}
}

func TestTriggerOverlaps(t *testing.T) {
	root := t.TempDir()
	var skills []QualityReport
	for name, desc := range map[string]string{
		"qt-cpp-review": "Review Qt C++ code for ownership, signals, slots, threading and model view mistakes. Use when reviewing Qt C++ changes.",
		"qt-qml-review": "Review Qt QML code for ownership, signals, bindings, threading and model view mistakes. Use when reviewing Qt QML changes.",
		"pdf-forms":     "Fill and flatten PDF forms with pypdf. Use when the user asks to fill a PDF form.",
	} {
		skills = append(skills, QualityReport{Name: name, Path: writeSkill(t, root, name, desc, "a\n")})
	}
	got := TriggerOverlaps(skills)
	if len(got) != 1 || got[0].Score < OverlapThreshold || !strings.Contains(got[0].A+got[0].B, "qt-cpp-review") || !strings.Contains(got[0].A+got[0].B, "qt-qml-review") {
		t.Fatalf("overlaps = %+v, want only the two Qt reviewers", got)
	}
}
