package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/hoangisreal/skillman/internal/core"
)

type setupReport struct {
	core.SetupPlan
	Applied bool                 `json:"applied"`
	Library []core.LibraryImport `json:"library,omitempty"`
	Install []core.Result        `json:"install,omitempty"`
	Error   string               `json:"error,omitempty"`
}

// stdinIsTerminal reports whether setup can ask before changing anything. A
// character-device check is not enough: /dev/null (CI, agents) is one too.
var stdinIsTerminal = func() bool { return term.IsTerminal(os.Stdin.Fd()) }

func cmdSetup(a *Args) int {
	d, err := projectDir(a, true)
	if err != nil {
		return fail(err)
	}
	plan, err := core.PlanSetup(d, a.List("pack"))
	if err != nil {
		return fail(err)
	}
	r := setupReport{SetupPlan: plan}
	n := plan.Counts()
	todo := n["install"] + n["import"]
	if !a.Has("json") {
		printSetupPlan(plan)
	}
	apply := a.Has("yes") && !a.Has("dry-run")
	if !apply && !a.Has("dry-run") && todo > 0 && !a.Has("json") && stdinIsTerminal() {
		outf("Import and install %d skill(s)? [y/N] ", todo)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		apply = strings.EqualFold(strings.TrimSpace(line), "y") || strings.EqualFold(strings.TrimSpace(line), "yes")
	}
	if !apply || todo == 0 {
		if a.Has("json") {
			printJSON(r)
		} else if todo > 0 {
			outf("Nothing changed. Apply with: skillman setup %s --yes%s\n", d, packFlags(a))
		} else {
			outf("Nothing to do.\n")
		}
		return 0
	}
	r.Applied = true
	r.Library, r.Install, err = core.ApplySetup(plan, a.Has("allow-risky"), func(repo string) {
		if !a.Has("json") {
			errfln("fetching %s …", repo)
		}
	})
	if err != nil {
		r.Error = err.Error()
	}
	rc := 0
	for _, li := range r.Library {
		if li.Action == "failed" {
			rc = 1
		}
	}
	for _, res := range r.Install {
		if !res.OK {
			rc = 1
		}
	}
	if err != nil {
		rc = 1
	}
	if a.Has("json") {
		printJSON(r)
		return rc
	}
	for _, li := range r.Library {
		if li.Action == "failed" {
			outf("  ✗ %s: %s\n", li.Name, li.Detail)
		}
	}
	s := core.SummarizeInstall(r.Install)
	outf("%d installed, %d already present, %d skipped, %d failed\n", s.Installed, s.Present, s.Skipped, s.Failed)
	for _, res := range r.Install {
		if !res.OK {
			outf("  ✗ %s: %s\n", res.Name, res.Message)
		}
	}
	if err != nil {
		errfln("%s", err)
	}
	for _, li := range r.Library {
		if li.Action == "failed" && strings.Contains(li.Detail, "--allow-risky") {
			outf("Review the audit findings above; skillman setup --yes --allow-risky imports those skills anyway.\n")
			break
		}
	}
	return rc
}

func packFlags(a *Args) string {
	var b strings.Builder
	for _, p := range a.List("pack") {
		b.WriteString(" --pack " + p)
	}
	return b.String()
}

func printSetupPlan(p core.SetupPlan) {
	outf("Project %s\n", p.Project)
	pack := ""
	for _, s := range p.Skills {
		if s.Pack != pack {
			pack = s.Pack
			reason := ""
			for _, sg := range p.Packs {
				if sg.Pack == pack {
					reason = sg.Reason
				}
			}
			outf("@%s (%s)\n", pack, reason)
		}
		where := ""
		switch s.Action {
		case "import":
			where = s.Source.Repo + "@" + shortCommit(s.Source.Commit)
		case "unavailable":
			where = s.Detail
		}
		tok := fmt.Sprintf("%dt", s.Tokens)
		if s.Estimated {
			tok = "≈" + tok
		}
		outf("  %-34s %-12s %6s  %s\n", s.Name, s.Action, tok, where)
	}
	for _, sg := range p.Packs {
		if sg.Pack == "" && sg.Stack != "" {
			outf("stack %s (%s): no curated pack; see skillman recommend --task <words>\n", sg.Stack, sg.Reason)
		}
	}
	n := p.Counts()
	outf("%d to import, %d from the library, %d already installed, %d unavailable\n", n["import"], n["install"], n["present"], n["unavailable"])
	outf("≈%d added description tokens → %d/%d\n", p.AddedTokens, p.BudgetAfter, p.Budget)
	if p.BudgetAfter > p.Budget {
		outf("warning: over the description token budget; pass --pack to set up fewer packs\n")
	}
}

func shortCommit(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
