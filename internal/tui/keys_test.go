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
