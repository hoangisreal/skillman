package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/hoangisreal/skillman/internal/core"
)

// cmdLint prints the static quality score of each skill and the pairs whose
// descriptions would trigger on the same requests.
func cmdLint(a *Args) int {
	lib := a.Has("library")
	minScore := 0
	if a.Has("min-score") {
		if minScore = a.Int("min-score", -1); minScore < 0 || minScore > 100 {
			return usage("--min-score requires a number from 0 to 100")
		}
	}
	if len(a.Pos) > 1 || (a.Has("C") && len(a.Pos) > 0) || (lib && (a.Has("C") || len(a.Pos) > 0)) {
		return usage("skillman lint [dir|skill-dir | -C dir | --library] [--min-score N] [--json]")
	}
	target, root := "", core.LIB
	if !lib {
		d, err := projectDir(a, true)
		if err != nil {
			return fail(err)
		}
		target, root = d, d
	}
	rep, err := core.Lint(target, lib)
	if err != nil {
		return fail(err)
	}
	rc := 0
	for _, s := range rep.Skills {
		if s.Score < minScore {
			rc = 1
		}
	}
	if a.Has("json") {
		printJSON(rep)
		return rc
	}
	if len(rep.Skills) == 0 {
		outf("no agent skills under %s (looked in %s)\n", root, strings.Join(core.AgentSkillRoots, ", "))
		return rc
	}
	skills := append([]core.QualityReport{}, rep.Skills...)
	sort.SliceStable(skills, func(i, j int) bool { return skills[i].Score < skills[j].Score })
	total := 0
	for _, s := range skills {
		total += s.Score
		if a.Has("q") && len(s.Issues) == 0 {
			continue
		}
		mark := "✓"
		switch {
		case s.Score < minScore:
			mark = "✗"
		case len(s.Issues) > 0:
			mark = "!"
		}
		outf("%s %3d  %s\n", mark, s.Score, relTo(root, s.Path))
		for _, i := range s.Issues {
			outf("         -%d %s\n", i.Points, i.Message)
		}
	}
	if len(rep.Overlaps) > 0 {
		outf("\ntrigger overlap (descriptions share ≥%d%% of their words; the agent may load either):\n", core.OverlapThreshold)
		for _, o := range rep.Overlaps {
			outf("  %3d%%  %s ↔ %s  (%s)\n", o.Score, o.A, o.B, strings.Join(o.Shared, ", "))
		}
	}
	summary := fmt.Sprintf("%d skills · average score %d · %d overlapping pairs", len(skills), total/len(skills), len(rep.Overlaps))
	if minScore > 0 {
		below := 0
		for _, s := range skills {
			if s.Score < minScore {
				below++
			}
		}
		summary += fmt.Sprintf(" · %d below --min-score %d", below, minScore)
	}
	outf("%s\n", summary)
	return rc
}
