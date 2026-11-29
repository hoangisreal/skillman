package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	tea "charm.land/bubbletea/v2"

	"github.com/hoangisreal/skillman/internal/core"
	"github.com/hoangisreal/skillman/internal/search"
)

// A tab's key() runs before its actions, so an action bound to a key the tab
// already consumes (j/k/g/G navigation) can never fire.
func TestTabActionsAreNotShadowedByNavigation(t *testing.T) {
	e := setup(t)
	d := newDriver(t, e.proj)
	m := d.m
	for i, tb := range m.tabs {
		m.setTab(i)
		for _, a := range tb.actions(m) {
			if len([]rune(a.key)) != 1 || a.key == " " {
				continue
			}
			msg := tea.KeyPressMsg{Code: []rune(a.key)[0], Text: a.key}
			if _, handled := tb.key(m, msg); handled {
				t.Errorf("tab %d (%s): action %q (%s) is swallowed by the tab's key handler", i+1, tb.title(), a.key, a.label)
			}
		}
	}
}

// Cancelling the install preview returns to the marked picker; confirming it closes the picker.
func TestManualPickerClosesAfterInstall(t *testing.T) {
	e := setup(t)
	d := newDriver(t, e.proj)
	m := d.m
	m.setTab(3)
	pt := m.tabs[3].(*projectTab)
	var rec search.Recommendation
	rec.HasStack = true
	pt.showSuggestions(m, rec, "")
	d.press("enter") // "Choose other skills"
	d.typeText("alpha")
	d.press("ctrl+x", "enter")
	check(t, len(m.modals) == 2, "preview opens over the picker: %d modals", len(m.modals))
	d.press("n")
	check(t, len(m.modals) == 1, "cancel returns to the picker: %d modals", len(m.modals))
	d.press("enter", "y")
	check(t, installed(e.proj)["alpha"], "alpha installed")
	check(t, len(m.modals) == 0, "picker still open after install: %d modals", len(m.modals))
}

// On a narrow terminal the preview pane is not drawn, so tab must not move focus into it.
func TestTabSkipsHiddenPreview(t *testing.T) {
	e := setup(t)
	d := newDriver(t, e.proj)
	m := d.m
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.render()

	lib := m.tabs[0].(*libraryTab)
	lib.setFocus(1)
	d.press("tab")
	check(t, lib.focus != 2, "library: tab from the list focused the hidden preview")
	lib.setFocus(0)
	d.send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	check(t, lib.focus != 2, "library: shift+tab from search focused the hidden preview")

	m.setTab(1)
	br := m.tabs[1].(*browseTab)
	m.render()
	br.setFocus(1)
	d.press("tab")
	check(t, br.focus != 3, "browse: tab from the list focused the hidden preview")
	br.setFocus(0)
	d.send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	check(t, br.focus != 3, "browse: shift+tab from the tree focused the hidden preview")

	// Focus already on the preview when the terminal shrinks moves back to the list.
	d.send(tea.WindowSizeMsg{Width: 160, Height: 45})
	m.render()
	br.setFocus(3)
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.render()
	check(t, br.focus == 1, "browse: focus stayed on the hidden preview after a resize: %d", br.focus)

	m.setTab(0)
	d.send(tea.WindowSizeMsg{Width: 160, Height: 45})
	m.render()
	lib.setFocus(2)
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.render()
	check(t, lib.focus == 1 && lib.tbl.focused, "library: focus stayed on the hidden preview after a resize: %d", lib.focus)
}

// At 80 columns every tab's footer still offers ? and ctrl+p, which reach the keys that did not fit.
func TestNarrowFooterKeepsHelpAndPalette(t *testing.T) {
	e := setup(t)
	d := newDriver(t, e.proj)
	m := d.m
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	for _, l := range []language{english, vietnamese} {
		m.lang = l
		for i := range m.tabs {
			m.setTab(i)
			m.render()
			f := ansi.Strip(m.footer(80))
			if !strings.Contains(f, "ctrl+p") || !strings.Contains(f, "? ") {
				t.Errorf("%s tab %d footer lacks ? or ctrl+p: %q", l, i+1, f)
			}
		}
	}
}

// Below 100 columns the Packs tab shows one pane at full width, so pack names fit.
func TestNarrowPacksTabShowsOnePane(t *testing.T) {
	e := setup(t)
	d := newDriver(t, e.proj)
	m := d.m
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.setTab(2)
	packs := m.tabs[2].(*packsTab)
	packs.setFocus(0)
	screen := ansi.Strip(m.render())
	if len(packs.sums) == 0 || !strings.Contains(screen, "@"+packs.sums[0].Name) {
		t.Fatalf("pack names cut on a narrow terminal:\n%s", screen)
	}
	if strings.Contains(screen, "Members") {
		t.Errorf("both panes drawn at 80 columns:\n%s", screen)
	}
	d.press("tab")
	if screen = ansi.Strip(m.render()); !strings.Contains(screen, "Members") || packs.tbl.area.w != 0 {
		t.Errorf("tab did not switch to the members pane:\n%s", screen)
	}
}

// ctrl+g imports a repository's skill into the library, then previews installing it.
func TestImportFromGitHubInTUI(t *testing.T) {
	e := setup(t)
	mkskill(t, filepath.Join(e.up, "skills"), "delta", "delta skill for testing", "body\n")
	sh(t, e.up, "git", "add", "-A")
	sh(t, e.up, "git", "commit", "-qm", "v2")
	sh(t, e.up, "git", "push", "-q", e.bare, "main")
	d := newDriver(t, e.proj)
	m := d.m
	d.press("ctrl+g")
	d.typeText("acme/skills")
	d.press("enter")
	if len(m.modals) != 1 {
		t.Fatalf("no skill picker after listing: %d modals", len(m.modals))
	}
	d.typeText("delta")
	d.press("enter") // import the current skill
	d.press("y")     // confirm the import
	if !core.Exists(filepath.Join(core.SKILLS, "delta", "SOURCE.json")) {
		t.Fatalf("delta not imported; modals=%d", len(m.modals))
	}
	d.press("y") // confirm the install preview
	if !installed(e.proj)["delta"] {
		t.Errorf("delta not installed into the project")
	}
}

// S plans the detected packs and installs them on confirmation.
func TestSetupProjectInTUI(t *testing.T) {
	e := setup(t)
	d := newDriver(t, e.proj)
	m := d.m
	m.setTab(3)
	d.press("S")
	if len(m.modals) != 1 {
		t.Fatalf("no setup confirmation: %d modals", len(m.modals))
	}
	d.press("y")
	got := installed(e.proj)
	for _, n := range []string{"tdd", "review-pr", "vue", "vitest"} {
		if !got[n] {
			t.Errorf("%s not installed by setup: %v", n, got)
		}
	}
}

// The suggest modal lists up to five choices with their reasons, a preview of all
// of them, upstream candidates and, without a task, project setup.
func TestSuggestModalShowsTopChoicesAndUpstream(t *testing.T) {
	e := setup(t)
	d := newDriver(t, e.proj)
	m := d.m
	m.setTab(3)
	var rec search.Recommendation
	for _, n := range []string{"alpha", "beta", "gamma", "vue", "vitest", "tdd"} {
		var c search.Choice
		c.Name, c.State, c.Reason, c.Evidence, c.AddedTokens = n, "", "vue", "package.json", 10
		rec.Shortlist = append(rec.Shortlist, c)
	}
	rec.Upstream = []search.UpstreamHint{{Name: "newone", Repo: "acme/skills", PreviewArgs: []string{"add", "acme/skills@abc", "--skill", "newone", "--dry-run"}}}
	m.tabs[3].(*projectTab).showSuggestions(m, rec, "")
	picker := m.modals[0].(*pickModal)
	var values []string
	for _, o := range picker.opts {
		values = append(values, o.value)
	}
	got := strings.Join(values, "|")
	for _, want := range []string{"alpha|beta|gamma|vue|vitest|", "Preview all suggested", "↓ newone", "Set up project", "Choose other skills"} {
		if !strings.Contains(got, want) {
			t.Errorf("suggest options lack %q: %s", want, got)
		}
	}
	if strings.Contains(got, "tdd") {
		t.Errorf("more than five suggestions: %s", got)
	}
}
