package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangisreal/skillman/internal/core"
)

// fakeUpstream serves acme/skills from a local Git repository with a license,
// two skills and a v1.0 tag. git runs in that repository.
func fakeUpstream(t *testing.T) (repo string, git func(args ...string) string) {
	t.Helper()
	gitBase := filepath.Join(t.TempDir(), "upstreams")
	repo = filepath.Join(gitBase, "acme", "skills.git")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	// file:// keeps clones shallow, as they are from GitHub.
	base := filepath.ToSlash(gitBase)
	if !strings.HasPrefix(base, "/") {
		base = "/" + base // file:///C:/... on Windows
	}
	t.Setenv("SKILLCORE_GIT_BASE", "file://"+base+"/")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "test")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "test@example.invalid")
	}
	core.Configure()
	git = func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=test", "-c", "user.email=test@example.invalid"}, args...)...)
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s: %v", args, b, err)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-q", "-b", "main")
	mkskill(t, repo, "example-skill", "Review example inputs")
	mkskill(t, repo, "second-skill", "Use on another example")
	if err := os.WriteFile(filepath.Join(repo, "LICENSE"), []byte("MIT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "first")
	git("tag", "v1.0")
	return repo, git
}

// freshLibrary points SKILL_LIBRARY at a directory that does not exist yet.
func freshLibrary(t *testing.T) string {
	t.Helper()
	lib := filepath.Join(t.TempDir(), "new-library")
	t.Setenv("SKILL_LIBRARY", lib)
	core.Configure()
	return lib
}

func TestImportCreatesCompleteLibraryOnFirstUse(t *testing.T) {
	setup(t)
	fakeUpstream(t)
	lib := freshLibrary(t)
	rc, _, errOut := run(t, "import", "acme/skills", "--skill", "example-skill")
	if rc != 0 {
		t.Fatalf("import: rc=%d %s", rc, errOut)
	}
	if !strings.Contains(errOut, "creating the skill library") {
		t.Errorf("no first-use notice: %q", errOut)
	}
	for _, p := range []string{"packs/core.yaml", "staging/repos.txt", ".git", "skills/skillman/SKILL.md", "skills/example-skill/SKILL.md"} {
		if !core.Exists(filepath.Join(lib, p)) {
			t.Errorf("library lacks %s after a first-use import", p)
		}
	}
	// The second command finds the library ready and says nothing about it.
	if _, _, errOut := run(t, "search", "example"); strings.Contains(errOut, "creating the skill library") {
		t.Errorf("library created twice: %q", errOut)
	}
}

func TestImportAcceptsRefsAndAbbreviatedCommits(t *testing.T) {
	setup(t)
	repo, git := fakeUpstream(t)
	tagged := git("rev-parse", "HEAD")
	mkskill(t, repo, "third-skill", "Added after the tag")
	git("add", ".")
	git("commit", "-qm", "second")
	head := git("rev-parse", "HEAD")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"acme/skills@v1.0"}, tagged},
		{[]string{"acme/skills@main"}, head},
		{[]string{"acme/skills@" + tagged[:7]}, tagged},
		{[]string{"acme/skills", "--commit", tagged[:10]}, tagged},
	} {
		var r importReport
		if rc := runJSON(t, &r, append(append([]string{"import"}, c.args...), "--list")...); rc != 0 || r.Commit != c.want {
			t.Errorf("%v: rc=%d commit=%s want %s (%s)", c.args, rc, r.Commit, c.want, r.Error)
		}
	}
	for _, bad := range [][]string{{"acme/skills@"}, {"acme/skills@nosuchref"}, {"acme/skills", "--commit", "abc"}} {
		if rc, _, _ := run(t, append(append([]string{"import"}, bad...), "--list")...); rc == 0 {
			t.Errorf("%v: accepted", bad)
		}
	}
}

func TestAddFromRepositoryInOneStep(t *testing.T) {
	_, proj := setup(t)
	fakeUpstream(t)
	freshLibrary(t)

	var preview importReport
	if rc := runJSON(t, &preview, "add", "acme/skills@v1.0", proj, "--skill", "example-skill", "--dry-run"); rc != 0 {
		t.Fatalf("dry run: rc=%d %+v", rc, preview)
	}
	if preview.Project == "" || preview.Budget == 0 || preview.AddedTokens == 0 || preview.BudgetAfter != preview.AddedTokens {
		t.Errorf("dry run lacks the token cost: %+v", preview)
	}
	if core.Exists(filepath.Join(proj, ".agents", "skills", "example-skill")) {
		t.Fatal("dry run installed the skill")
	}

	if rc, out, errOut := run(t, "add", "acme/skills", "-C", proj, "--skill", "example-skill"); rc != 0 {
		t.Fatalf("add: rc=%d %s %s", rc, out, errOut)
	}
	for _, p := range []string{filepath.Join(core.SKILLS, "example-skill", "SKILL.md"), filepath.Join(proj, ".agents", "skills", "example-skill", "SKILL.md")} {
		if !core.Exists(p) {
			t.Errorf("missing %s", p)
		}
	}

	// Several skills and no choice: list them and ask, without installing.
	rc, out, errOut := run(t, "add", "acme/skills", proj)
	if rc != 2 || !strings.Contains(out, "second-skill") || !strings.Contains(errOut, "--skill") {
		t.Errorf("no selection: rc=%d out=%q err=%q", rc, out, errOut)
	}
	for _, bad := range [][]string{{"add", "tdd", "--skill", "x"}, {"add", "acme/skills", "--force", "--skill", "x"}} {
		if rc, _, _ := run(t, bad...); rc != 2 {
			t.Errorf("%v: rc=%d, want a usage error", bad, rc)
		}
	}
}

func TestRecommendOffersCatalogSkillsWithoutTask(t *testing.T) {
	setup(t)
	freshLibrary(t)
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, "package.json"), []byte(`{"dependencies":{"react":"^19","next":"^16"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Shortlist []any `json:"shortlist"`
		Upstream  []struct {
			Name        string   `json:"name"`
			Repo        string   `json:"repo"`
			PreviewArgs []string `json:"preview_args"`
		} `json:"upstream"`
		Message string `json:"message"`
	}
	if rc := runJSON(t, &rec, "recommend", proj, "--brief"); rc != 0 {
		t.Fatalf("rc=%d %+v", rc, rec)
	}
	if len(rec.Shortlist) != 0 || len(rec.Upstream) == 0 || !strings.Contains(rec.Message, "skillman setup") {
		t.Fatalf("a new library gets no upstream path: %+v", rec)
	}
	u := rec.Upstream[0]
	if len(u.PreviewArgs) < 2 || u.PreviewArgs[0] != "add" || !strings.HasPrefix(u.PreviewArgs[1], u.Repo+"@") || len(u.PreviewArgs[1]) != len(u.Repo)+41 {
		t.Errorf("preview args do not pin a commit: %v", u.PreviewArgs)
	}
}

func TestSetupImportsAndInstallsPackSkills(t *testing.T) {
	_, proj := setup(t)
	_, git := fakeUpstream(t)
	freshLibrary(t)
	if rc, _, errOut := run(t, "init"); rc != 0 {
		t.Fatal(errOut)
	}
	commit := git("rev-parse", "HEAD")
	catalog := `[{"repo":"acme/skills","tier":"official","group":"core","status":"ok","commit":"` + commit + `","licenses":["LICENSE"],"skills":[` +
		`{"name":"example-skill","path":"skills/example-skill","lines":5,"description":"Review example inputs"},` +
		`{"name":"second-skill","path":"skills/second-skill","lines":5,"description":"Use on another example"}]}]`
	for p, body := range map[string]string{
		filepath.Join(core.STAGING, "candidates.json"): catalog,
		filepath.Join(core.PACKS, "acme.yaml"):         "name: acme\ndescription: Acme skills\nskills:\n- example-skill\n- second-skill\n- nowhere-skill\n",
	} {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var plan setupReport
	if rc := runJSON(t, &plan, "setup", proj, "--pack", "acme"); rc != 0 || plan.Applied {
		t.Fatalf("plan: rc=%d %+v", rc, plan)
	}
	if n := plan.Counts(); n["import"] != 2 || n["unavailable"] != 1 || plan.AddedTokens == 0 {
		t.Fatalf("plan counts %v, tokens %d", n, plan.AddedTokens)
	}
	if core.Exists(filepath.Join(proj, ".agents", "skills", "example-skill")) {
		t.Fatal("a plan without --yes installed skills")
	}

	var done setupReport
	if rc := runJSON(t, &done, "setup", proj, "--pack", "acme", "--yes"); rc != 0 || !done.Applied {
		t.Fatalf("apply: rc=%d %+v", rc, done)
	}
	for _, n := range []string{"example-skill", "second-skill"} {
		if !core.Exists(filepath.Join(proj, ".agents", "skills", n, "SKILL.md")) || !core.Exists(filepath.Join(core.SKILLS, n, "SOURCE.json")) {
			t.Errorf("%s not imported and installed", n)
		}
	}
	// A second run finds everything present.
	var again setupReport
	if runJSON(t, &again, "setup", proj, "--pack", "acme"); again.Counts()["present"] != 2 {
		t.Errorf("second plan: %v", again.Counts())
	}
}

func TestSetupReportsSkillsTheLicenseGateRefuses(t *testing.T) {
	_, proj := setup(t)
	_, git := fakeUpstream(t)
	git("rm", "-q", "LICENSE")
	git("commit", "-qm", "drop license")
	freshLibrary(t)
	run(t, "init")
	commit := git("rev-parse", "HEAD")
	os.WriteFile(filepath.Join(core.PACKS, "acme.yaml"), []byte("name: acme\ndescription: Acme\nskills:\n- example-skill\n"), 0o644)
	writeCatalog := func(licenses string) {
		os.WriteFile(filepath.Join(core.STAGING, "candidates.json"), []byte(`[{"repo":"acme/skills","tier":"community","status":"ok","commit":"`+commit+
			`","licenses":`+licenses+`,"skills":[{"name":"example-skill","path":"skills/example-skill","description":"Review example inputs"}]}]`), 0o644)
	}
	// The catalog knows there is no license: the plan says so and nothing is fetched.
	writeCatalog("[]")
	rc, out, _ := run(t, "setup", proj, "--pack", "acme", "--yes")
	if rc != 0 || !strings.Contains(out, "unavailable") || !strings.Contains(out, "no license") {
		t.Errorf("plan: rc=%d out=%s", rc, out)
	}
	// A stale catalog claims a license: the import gate still refuses the skill.
	writeCatalog(`["LICENSE"]`)
	rc, out, _ = run(t, "setup", proj, "--pack", "acme", "--yes")
	if rc != 1 || !strings.Contains(out, "no license found") {
		t.Errorf("apply: rc=%d out=%s", rc, out)
	}
	if core.Exists(filepath.Join(proj, ".agents", "skills", "example-skill")) {
		t.Error("installed a skill without a license")
	}
}

func TestHelpGroupsEveryCommandOnce(t *testing.T) {
	setup(t)
	_, out, _ := run(t, "--help")
	for _, c := range commands {
		if c.hidden {
			continue
		}
		head := "\n  " + c.name + " "
		if n := strings.Count(out, head) + strings.Count(out, "\n  "+c.name+"\n"); n != 1 {
			t.Errorf("%s listed %d times in help", c.name, n)
		}
	}
	if strings.Contains(out, "\nOther:\n") {
		t.Error("a command has no help group")
	}
	if strings.Index(out, "\n  setup ") > strings.Index(out, "\n  init ") {
		t.Error("setup should come before init")
	}
}

// Review findings: each case failed before its fix.
func TestZeroSetupReviewFindings(t *testing.T) {
	_, proj := setup(t)
	repo, git := fakeUpstream(t)
	// A skill whose SKILL.md sits at the repository root (catalog path ".").
	rootRepo := filepath.Join(filepath.Dir(repo), "rooty.git")
	os.MkdirAll(rootRepo, 0o755)
	runGit := func(dir string, args ...string) string {
		t.Helper()
		b, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, b)
		}
		return strings.TrimSpace(string(b))
	}
	runGit(rootRepo, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(rootRepo, "SKILL.md"), []byte("---\nname: rooty\ndescription: A root skill\n---\nbody\n"), 0o644)
	os.WriteFile(filepath.Join(rootRepo, "LICENSE"), []byte("MIT\n"), 0o644)
	runGit(rootRepo, "add", ".")
	runGit(rootRepo, "commit", "-qm", "root")
	rootCommit := runGit(rootRepo, "rev-parse", "HEAD")

	lib := freshLibrary(t)
	// A bare add or info is a usage error and creates no library.
	for _, args := range [][]string{{"add"}, {"info"}, {"import"}} {
		if rc, _, _ := run(t, args...); rc != 2 || core.Exists(lib) {
			t.Fatalf("%v: rc=%d, library created=%v", args, rc, core.Exists(lib))
		}
	}
	// Parallel first runs wait for one init.
	errs := make(chan error, 8)
	for range 8 {
		go func() { errs <- ensureLibrary() }()
	}
	for range 8 {
		if err := <-errs; err != nil {
			t.Fatalf("parallel first use: %v", err)
		}
	}
	if !libraryReady() {
		t.Fatal("library not ready after parallel init")
	}

	catalog := `[{"repo":"acme/skills","tier":"official","status":"ok","commit":"` + git("rev-parse", "HEAD") + `","licenses":["LICENSE"],"skills":[` +
		`{"name":"example-skill","path":"skills/example-skill","description":"Review example inputs"}]},` +
		`{"repo":"acme/rooty","tier":"official","status":"ok","commit":"` + rootCommit + `","licenses":["LICENSE"],"skills":[` +
		`{"name":"rooty","path":".","description":"A root skill"}]}]`
	os.WriteFile(filepath.Join(core.STAGING, "candidates.json"), []byte(catalog), 0o644)
	os.WriteFile(filepath.Join(core.PACKS, "acme.yaml"), []byte("name: acme\ndescription: Acme\nskills:\n- example-skill\n- rooty\n"), 0o644)

	// --dry-run wins over --yes.
	if rc, out, _ := run(t, "setup", proj, "--pack", "acme", "--dry-run", "--yes"); rc != 0 || core.Exists(filepath.Join(core.SKILLS, "rooty")) {
		t.Fatalf("--dry-run --yes changed the library: rc=%d %s", rc, out)
	}
	// A repository-root skill imports.
	if rc, out, _ := run(t, "setup", proj, "--pack", "acme", "--yes"); rc != 0 || !core.Exists(filepath.Join(proj, ".agents", "skills", "rooty", "SKILL.md")) {
		t.Fatalf("root skill not set up: rc=%d %s", rc, out)
	}
	// add <owner/repo> <word>: a word that is no directory is a usage error, not a project path.
	if rc, _, errOut := run(t, "add", "acme/skills", "example-skill"); rc != 2 || !strings.Contains(errOut, "--skill example-skill") {
		t.Errorf("add repo word: rc=%d %s", rc, errOut)
	}
	if rc, _, _ := run(t, "add", "acme/skills", proj, "-C", proj, "--skill", "example-skill"); rc != 2 {
		t.Errorf("add with a directory and -C: rc=%d", rc)
	}
}

// A curated pin that renames a skill (review-pr is the code-review folder) is hinted
// through setup, which installs it under the pack's name.
func TestRenamedStarterHintUsesSetup(t *testing.T) {
	setup(t)
	freshLibrary(t)
	var rec struct {
		Upstream []struct {
			Name        string   `json:"name"`
			PreviewArgs []string `json:"preview_args"`
		} `json:"upstream"`
	}
	runJSON(t, &rec, "recommend", t.TempDir(), "--brief")
	found := false
	for _, u := range rec.Upstream {
		if u.Name == "review-pr" {
			found = true
			if len(u.PreviewArgs) == 0 || u.PreviewArgs[0] != "setup" {
				t.Errorf("review-pr hint: %v", u.PreviewArgs)
			}
		}
	}
	if !found {
		t.Fatalf("no review-pr hint: %+v", rec.Upstream)
	}
}
