package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hoangisreal/skillman/internal/core"
	"github.com/hoangisreal/skillman/internal/search"
)

func TestUsageBeforeExecution(t *testing.T) {
	lib, project := setup(t)
	t.Chdir(project)
	t.Setenv("SKILLCORE_GIT_BASE", filepath.ToSlash(t.TempDir())+"/")
	core.Configure()
	before := core.TreeHash(project)
	for _, args := range [][]string{
		{"add", "tdd", "--dryrun"}, {"update", "--dryrun"}, {"status", "-C"},
		{"remove", "tdd", "-C", "--json"}, {"install", "tdd", "-C="},
		{"library", "apply", "--nocommit"}, {"library", "apply", "--strict"},
		{"agent-setup", "--dryrun"}, {"upstream", "import", "--dryrun"},
		{"bootstrap", "--pack", "--dry-run"}, {"audit", "--fail-on", "warn"},
		{"trash", "empty", "--yes=false"}, {"trash", "--yes"},
		{"search", "vue", "--limit", "abc"}, {"recommend", "--extra=x"}, {"upstream", "verify", "-j", "1.5"},
	} {
		if rc, _, msg := run(t, args...); rc != 2 || msg == "" {
			t.Errorf("%v: rc=%d %s", args, rc, msg)
		}
	}
	for _, args := range [][]string{{"trash", "empty", "--yes", "--help"}, {"install", "--help"}, {"library", "check", "--help"}, {"add", "tdd", "-h"}} {
		if rc, out, _ := run(t, args...); rc != 0 || !strings.HasPrefix(out, "skillman ") {
			t.Errorf("%v: rc=%d %s", args, rc, out)
		}
	}
	if core.TreeHash(project) != before {
		t.Error("invalid invocation modified the project")
	}
	var reports []core.AuditReport
	if rc := runJSON(t, &reports, "audit", "-C="+filepath.Join(lib, "skills", "vitest")); rc != 0 || len(reports) != 1 || reports[0].Name != "vitest" {
		t.Fatalf("audit -C: %d %+v", rc, reports)
	}
}

func TestProjectSkillDiscovery(t *testing.T) {
	lib, p := setup(t)
	mkskill(t, lib, "shop-checkout", "An unrelated library version")
	runOK(t, "library", "rebuild-index")
	runOK(t, "new", "shop-checkout", "--project", "-C", p, "-d", "Calculate cart totals VAT and payment for checkout")
	var info struct{ Source, Body, Path string }
	if rc := runJSON(t, &info, "info", "shop-checkout", "-C", p, "--body"); rc != 0 || info.Source != "project" || !strings.Contains(info.Body, "payment") {
		t.Errorf("info: %+v", info)
	}
	got, err := os.Stat(info.Path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(core.Dest(p, "shop-checkout"))
	if err != nil || !os.SameFile(got, want) {
		t.Fatalf("info path %q does not identify the project skill: %v", info.Path, err)
	}
	if rc, out, _ := run(t, "diff", "shop-checkout", "-C", p); rc != 0 || strings.Contains(out, "+++") || !strings.Contains(out, "project") {
		t.Errorf("diff: %d %s", rc, out)
	}
	for task, name := range map[string]string{"cart totals vat payment": "shop-checkout", "viết test cho component vue": "vue-testing-best-practices"} {
		var rec search.Recommendation
		if rc := runJSON(t, &rec, "recommend", "-C", p, "--task", task, "--brief"); rc != 0 || len(rec.Shortlist) == 0 || rec.Shortlist[0].Name != name {
			t.Errorf("%s: %+v", task, rec.Shortlist)
		}
		if name == "shop-checkout" && len(rec.InstallArgs) > 0 {
			t.Error(rec.InstallArgs)
		}
	}
	t.Setenv("SKILL_LIBRARY", filepath.Join(t.TempDir(), "absent"))
	core.Configure()
	var rec search.Recommendation
	if rc := runJSON(t, &rec, "recommend", "-C", p, "--task", "cart totals", "--brief"); rc != 0 || len(rec.Shortlist) != 1 || rec.Shortlist[0].Source != "project" || rec.Shortlist[0].InLibrary {
		t.Fatalf("standalone project: %d %+v", rc, rec.Shortlist)
	}
}

func TestGlobalSetupInspection(t *testing.T) {
	_, p := setup(t)
	runOK(t, "agent-setup")
	var report core.AgentStatusReport
	runJSON(t, &report, "status", "-C", p, "--agents", "--include-global")
	for _, a := range report.Agents {
		if a.ID != "cursor" && a.ID != "opencode" {
			continue
		}
		if runtime.GOOS != "windows" && (len(a.Skills) != 1 || a.Skills[0].State != "available" || len(a.Skills[0].Aliases) != 1) {
			t.Errorf("%s: %+v", a.ID, a.Skills)
		}
	}
}

func TestMissingPathsUnderReadOnlyHome(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires POSIX permissions")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SKILL_LIBRARY", "")
	core.Configure()
	if err := os.Chmod(home, 0555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(home, 0755)
	if rc, _, msg := run(t, "recommend", "-C", t.TempDir()); rc != 1 || !strings.Contains(msg, "sandbox") || strings.Contains(msg, "skillman init") {
		t.Errorf("recommend: %d %s", rc, msg)
	}
	for _, c := range selfChecks() {
		if (c.Check == "agents" || c.Check == "library") && (!strings.Contains(c.Message, "sandbox") || strings.Contains(c.Fix, "skillman")) {
			t.Errorf("%+v", c)
		}
	}
}

func TestInitWithoutGitIdentity(t *testing.T) {
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "EMAIL"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("SKILL_LIBRARY", filepath.Join(t.TempDir(), "library"))
	core.Configure()
	runOK(t, "init")
	if r := core.Git([]string{"rev-parse", "--verify", "HEAD"}, core.LIB, 30); r.Code != 0 {
		t.Fatal("missing initial commit", r.Stderr)
	}
	if r := core.Git([]string{"status", "--porcelain"}, core.LIB, 30); r.Code != 0 || r.Stdout != "" {
		t.Fatal("dirty initial library", r)
	}
}

func TestManagedAgentCopyVersions(t *testing.T) {
	lib, _ := setup(t)
	path := filepath.Join(t.TempDir(), "skillman")
	src := filepath.Join(lib, "skills", core.SelfSkill)
	md := filepath.Join(src, "SKILL.md")
	current, err := os.ReadFile(md)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(md, []byte("old shipped skill"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := core.SetupSkillCopy(src, path, false, false); err != nil {
		t.Fatal(err)
	}
	if check := agentCopyCheck(path); check.Fix != "skillman init, then skillman agent-setup" {
		t.Fatal(check)
	}
	if err := os.WriteFile(md, current, 0644); err != nil {
		t.Fatal(err)
	}
	if check := agentCopyCheck(path); check.Fix != "skillman agent-setup" {
		t.Fatal(check)
	}
	if err := core.SetupSkillCopy(src, path, false, false); err != nil {
		t.Fatal(err)
	}
	if check := agentCopyCheck(path); check.Level != "ok" {
		t.Fatal(check)
	}
}
