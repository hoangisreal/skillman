package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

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
