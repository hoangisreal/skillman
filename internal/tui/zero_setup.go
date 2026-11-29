package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hoangisreal/skillman/internal/core"
)

// importFromGitHub asks for a repository, lists its skills, imports the marked ones
// into the library (license and audit gates apply) and then previews installing
// them into the project.
func (m *Model) importFromGitHub() tea.Cmd {
	m.push(ask(m.lang.text("GitHub repository (owner/repo, owner/repo@ref or a GitHub URL)"), "", "owner/repo", func(m *Model, source string) tea.Cmd {
		source = strings.TrimSpace(source)
		if source == "" {
			return nil
		}
		if _, ok := core.ImportRepo(source); !ok {
			return m.notify(m.lang.format("not a GitHub repository: %s", source), true)
		}
		return m.async(m.lang.format("listing %s …", source), func(func(string)) tea.Msg {
			src, err := core.DiscoverImport(source, "")
			if err != nil {
				return doneMsg{note: err.Error(), isErr: true}
			}
			return doneMsg{then: func(m *Model) tea.Cmd { return m.pickImport(src) }}
		})
	}))
	return nil
}

func (m *Model) pickImport(src core.ImportSource) tea.Cmd {
	inLibrary := map[string]bool{}
	for _, r := range m.d.rows {
		inLibrary[r.Name] = true
	}
	opts := make([]option, 0, len(src.Skills))
	for _, s := range src.Skills {
		label := s.Description
		if inLibrary[s.Name] {
			label = m.lang.text("in library") + " · " + label
		}
		opts = append(opts, option{s.Name, label})
	}
	title := fmt.Sprintf("%s @ %s", src.Repo, short12(src.Commit))
	picker := pick(title, opts, nil)
	picker.filter.placeholder = m.lang.text("filter · ctrl+x mark · enter import")
	picker.pickMany = func(m *Model, names []string) tea.Cmd {
		selected, err := src.Select(names)
		if err != nil {
			return m.notify(err.Error(), true)
		}
		return m.confirmImport(src, selected)
	}
	m.push(picker)
	return nil
}

// runHint follows an upstream hint: a project setup, or one pinned import.
func (m *Model) runHint(args []string, name string) tea.Cmd {
	if len(args) > 0 && args[0] == "setup" {
		return m.setupProject()
	}
	if len(args) > 1 {
		return m.importSkill(args[1], name)
	}
	return nil
}

// importSkill imports one skill from a pinned source (owner/repo@commit) after confirmation.
func (m *Model) importSkill(source, name string) tea.Cmd {
	return m.async(m.lang.format("listing %s …", source), func(func(string)) tea.Msg {
		src, err := core.DiscoverImport(source, "")
		if err == nil {
			var sel []core.ImportSkill
			if sel, err = src.Select([]string{name}); err == nil {
				return doneMsg{then: func(m *Model) tea.Cmd { return m.confirmImport(src, sel) }}
			}
		}
		return doneMsg{note: err.Error(), isErr: true}
	})
}

// confirmImport imports the selected skills into the library, then previews installing them.
func (m *Model) confirmImport(src core.ImportSource, selected []core.ImportSkill) tea.Cmd {
	title := fmt.Sprintf("%s @ %s", src.Repo, short12(src.Commit))
	msg := m.lang.format("Import %d skill(s) from %s into the library?\nEach one is audited and needs a license; the install preview follows.", len(selected), title)
	m.push(confirm(msg, false, func(m *Model) tea.Cmd {
		proj := m.project
		return m.async(m.lang.format("importing from %s …", src.Repo), func(func(string)) tea.Msg {
			out, _, err := core.ImportToLibrary(src, selected, false, false, "")
			if err != nil {
				return doneMsg{note: err.Error(), isErr: true, reindex: true}
			}
			var items []core.Item
			var failed []string
			for _, li := range out {
				if li.Action == "imported" || li.Action == "reused" {
					items = append(items, core.Item{Name: li.Name, Manual: true})
				} else {
					failed = append(failed, li.Name+": "+li.Detail)
				}
			}
			d := doneMsg{reindex: true}
			if len(failed) > 0 {
				d.title, d.text = "import", strings.Join(failed, "\n")
			}
			if len(items) > 0 {
				d.then = func(m *Model) tea.Cmd {
					if m.project != proj {
						return nil
					}
					return m.installItems(items, src.Repo, nil)
				}
			}
			return d
		})
	}))
	return nil
}

// setupProject plans the project's packs, shows the plan and applies it on confirmation.
func (m *Model) setupProject() tea.Cmd {
	proj, lang := m.project, m.lang
	return m.async(lang.text("planning project setup …"), func(func(string)) tea.Msg {
		plan, err := core.PlanSetup(proj, nil)
		if err != nil {
			return doneMsg{note: err.Error(), isErr: true}
		}
		return doneMsg{then: func(m *Model) tea.Cmd {
			n := plan.Counts()
			var b strings.Builder
			for _, s := range plan.Skills {
				where := ""
				if s.Action == "import" {
					where = " · " + s.Source.Repo
				} else if s.Detail != "" {
					where = " · " + s.Detail
				}
				fmt.Fprintf(&b, "@%s  %s · %s%s\n", s.Pack, s.Name, m.lang.text(setupActionLabel[s.Action]), where)
			}
			if n["import"]+n["install"] == 0 {
				m.push(newTextModal(m.lang.text("Project setup"), b.String()+"\n"+m.lang.text("Nothing to do.")))
				return nil
			}
			msg := m.lang.format("Set up %s: import %d, install %d from the library (%d already installed, %d unavailable)\n≈%d added description tokens → %d/%d",
				plan.Project, n["import"], n["install"], n["present"], n["unavailable"], plan.AddedTokens, plan.BudgetAfter, plan.Budget)
			if plan.BudgetAfter > plan.Budget {
				msg += "\n⚠ " + m.lang.text("over the description token budget")
			}
			m.push(confirm(msg+"\n\n"+b.String(), plan.BudgetAfter > plan.Budget, func(m *Model) tea.Cmd {
				return m.async(m.lang.text("setting up the project …"), func(progress func(string)) tea.Msg {
					imports, rs, err := core.ApplySetup(plan, false, func(repo string) { progress(lang.format("fetching %s …", repo)) })
					var lines []string
					for _, li := range imports {
						if li.Action == "failed" {
							lines = append(lines, "✗ "+li.Name+": "+li.Detail)
						}
					}
					s := core.SummarizeInstall(rs)
					note := lang.format("%d installed, %d already present, %d skipped, %d failed", s.Installed, s.Present, s.Skipped, s.Failed)
					d := doneMsg{note: note, isErr: err != nil || len(lines) > 0 || !s.OK(), reindex: true}
					if err != nil {
						lines = append(lines, err.Error())
					}
					if len(lines) > 0 {
						d.title, d.text = "Project setup", strings.Join(lines, "\n")
					}
					return d
				})
			}))
			return nil
		}}
	})
}

// setupActionLabel names a setup action for display ("unavailable" already
// translates as "unreadable" elsewhere).
var setupActionLabel = map[string]string{"import": "import", "install": "install", "present": "already installed", "unavailable": "no source"}

func short12(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
