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

func TestTrustPolicyBlocksUntrustedSources(t *testing.T) {
	_, proj := setup(t)
	fakeUpstream(t)
	// example-skill comes from acme/skills.
	if rc, out, errOut := run(t, "add", "acme/skills", "-C", proj, "--skill", "example-skill"); rc != 0 {
		t.Fatalf("add: %s %s", out, errOut)
	}
	run(t, "remove", "example-skill", "-C", proj)

	if rc, out, _ := run(t, "trust", "-C", proj, "--add", "someone-else", "--add", "other/repo"); rc != 0 || !strings.Contains(out, "someone-else/*") {
		t.Fatalf("trust add: rc=%d %s", rc, out)
	}
	// A library skill from an untrusted repo is blocked, in the preview and the install.
	var preview core.InstallPreview
	runJSON(t, &preview, "add", "example-skill", "-C", proj, "--dry-run")
	if len(preview.Skills) != 1 || preview.Skills[0].Action != "blocked" || !strings.Contains(preview.Skills[0].Reason, "not trusted") {
		t.Errorf("preview: %+v", preview.Skills)
	}
	if rc, _, _ := run(t, "add", "example-skill", "-C", proj); rc == 0 || core.Exists(filepath.Join(proj, ".agents", "skills", "example-skill")) {
		t.Errorf("installed an untrusted skill: rc=%d", rc)
	}
	// A local library skill without an upstream is still allowed.
	if rc, out, _ := run(t, "add", "tdd", "-C", proj); rc != 0 {
		t.Errorf("local skill blocked: %s", out)
	}
	// add <owner/repo> refuses before importing anything.
	if rc, out, _ := run(t, "add", "acme/skills", "-C", proj, "--skill", "second-skill"); rc == 0 || core.Exists(filepath.Join(core.SKILLS, "second-skill")) {
		t.Errorf("imported from an untrusted repo: rc=%d %s", rc, out)
	}
	// Trusting the owner allows it again; --clear removes the policy.
	run(t, "trust", "-C", proj, "--add", "acme")
	if rc, out, _ := run(t, "add", "example-skill", "-C", proj); rc != 0 {
		t.Errorf("trusted owner still blocked: %s", out)
	}
	var policy struct {
		Active bool `json:"active"`
	}
	if runJSON(t, &policy, "trust", "-C", proj, "--clear"); policy.Active {
		t.Error("--clear left a policy")
	}
	// A malformed policy is an error, not "allow all".
	manifest := filepath.Join(proj, ".agents", "skill-manifest.json")
	b, _ := os.ReadFile(manifest)
	os.WriteFile(manifest, []byte(strings.Replace(string(b), `"version": 1`, `"trust": "acme", "version": 1`, 1)), 0o644)
	if rc, _, errOut := run(t, "status", "-C", proj); rc == 0 || !strings.Contains(errOut, "trust") {
		t.Errorf("malformed trust accepted: rc=%d %s", rc, errOut)
	}
}

func TestSetupSkipsUntrustedSources(t *testing.T) {
	_, proj := setup(t)
	_, git := fakeUpstream(t)
	freshLibrary(t)
	run(t, "init")
	os.WriteFile(filepath.Join(core.STAGING, "candidates.json"), []byte(`[{"repo":"acme/skills","tier":"official","status":"ok","commit":"`+git("rev-parse", "HEAD")+
		`","licenses":["LICENSE"],"skills":[{"name":"example-skill","path":"skills/example-skill","description":"Review example inputs"}]}]`), 0o644)
	os.WriteFile(filepath.Join(core.PACKS, "acme.yaml"), []byte("name: acme\ndescription: Acme\nskills:\n- example-skill\n"), 0o644)
	run(t, "trust", "-C", proj, "--add", "someone-else")
	var plan setupReport
	runJSON(t, &plan, "setup", proj, "--pack", "acme")
	if len(plan.Skills) != 1 || plan.Skills[0].Action != "unavailable" || !strings.Contains(plan.Skills[0].Detail, "not trusted") {
		t.Errorf("plan: %+v", plan.Skills)
	}
}

func TestAgentsMDKeepsTheSkillListCurrent(t *testing.T) {
	_, proj := setup(t)
	run(t, "add", "tdd", "-C", proj)
	agents := filepath.Join(proj, "AGENTS.md")
	os.WriteFile(agents, []byte("# Rules\n\nUse tabs.\n"), 0o644)
	if rc, _, errOut := run(t, "agents-md", "-C", proj); rc != 0 {
		t.Fatal(errOut)
	}
	b, _ := os.ReadFile(agents)
	text := string(b)
	if !strings.HasPrefix(text, "# Rules\n\nUse tabs.\n") || !strings.Contains(text, "- `tdd` (`.agents/skills/tdd/SKILL.md`): Test-driven development loop") {
		t.Fatalf("AGENTS.md:\n%s", text)
	}
	if rc, _, _ := run(t, "agents-md", "-C", proj, "--check"); rc != 0 {
		t.Error("fresh list reported out of date")
	}
	// A second run changes nothing; a new skill makes --check fail until the next sync.
	run(t, "agents-md", "-C", proj)
	if b2, _ := os.ReadFile(agents); string(b2) != text {
		t.Error("second run changed AGENTS.md")
	}
	run(t, "add", "vitest", "-C", proj)
	if rc, _, _ := run(t, "agents-md", "-C", proj, "--check"); rc != 1 {
		t.Error("stale list passed --check")
	}
	run(t, "agents-md", "-C", proj)
	if b3, _ := os.ReadFile(agents); strings.Count(string(b3), "skillman:skills start") != 1 || !strings.Contains(string(b3), "`vitest`") {
		t.Errorf("updated block:\n%s", b3)
	}
	// Only a path inside the project; a lone marker is an error, not a duplicate block.
	if rc, _, _ := run(t, "agents-md", "-C", proj, "--file", "../x.md"); rc != 2 {
		t.Errorf("outside path: rc=%d", rc)
	}
	os.WriteFile(agents, []byte("<!-- skillman:skills start -->\nhalf\n"), 0o644)
	if rc, _, _ := run(t, "agents-md", "-C", proj); rc == 0 {
		t.Error("accepted a lone marker")
	}
}

// A project set up by `npx skills`: a skills-lock.json and a copy in .agents/skills.
func TestImportLockAdoptsAndInstalls(t *testing.T) {
	_, proj := setup(t)
	repo, git := fakeUpstream(t)
	commit := git("rev-parse", "HEAD")
	if err := core.CopyTree(filepath.Join(repo, "skills", "example-skill"), filepath.Join(proj, ".agents", "skills", "example-skill"), nil); err != nil {
		t.Fatal(err)
	}
	lock := `{"version": 2, "skills": {
		"example-skill": {"source": "acme/skills", "sourceType": "github", "commit": "` + commit + `", "skillPath": "skills/example-skill/SKILL.md", "computedHash": "x"},
		"second-skill": {"source": "acme/skills", "sourceType": "github", "commit": "` + commit + `", "skillPath": "skills/second-skill", "computedHash": "y"},
		"mine": {"source": "./mine", "sourceType": "local", "computedHash": "z"}}}`
	os.WriteFile(filepath.Join(proj, "skills-lock.json"), []byte(lock), 0o644)

	var dry lockReport
	if rc := runJSON(t, &dry, "import-lock", "-C", proj, "--dry-run"); rc != 0 || len(dry.Skills) != 3 {
		t.Fatalf("dry run: rc=%d %+v", rc, dry)
	}
	if core.Exists(filepath.Join(core.SKILLS, "second-skill")) || core.Exists(filepath.Join(proj, ".agents", "skills", "second-skill")) {
		t.Fatal("dry run changed something")
	}

	var rep lockReport
	if rc := runJSON(t, &rep, "import-lock", "-C", proj); rc != 0 {
		t.Fatalf("import-lock: rc=%d %+v", rc, rep)
	}
	by := map[string]lockItem{}
	for _, s := range rep.Skills {
		by[s.Name] = s
	}
	if by["mine"].Library != "skipped" || by["example-skill"].Resolved != commit {
		t.Errorf("report: %+v", rep.Skills)
	}
	man, _, err := core.LoadProjectManifest(proj)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"example-skill", "second-skill"} {
		if man.Skills[n] == nil || !core.Exists(filepath.Join(proj, ".agents", "skills", n, "SKILL.md")) {
			t.Errorf("%s not tracked in the project: %+v", n, by[n])
		}
	}
	if rc, out, _ := run(t, "verify", proj); rc != 0 {
		t.Errorf("verify after import-lock: %s", out)
	}
}

// claude_mode "off": a project that does not use Claude Code keeps no .claude/skills.
func TestClaudeModeOff(t *testing.T) {
	_, proj := setup(t)
	if rc, out, _ := run(t, "add", "tdd", "vitest", "-C", proj); rc != 0 {
		t.Fatal(out)
	}
	orig, _ := core.ClaudeMode(proj) // copy on Windows runners without symlinks
	// A folder the user made in .claude/skills is not skillman's to remove.
	os.MkdirAll(filepath.Join(proj, ".claude", "skills", "hand-made"), 0o755)
	os.WriteFile(filepath.Join(proj, ".claude", "skills", "hand-made", "SKILL.md"), []byte("---\nname: hand-made\ndescription: x\n---\n"), 0o644)

	if rc, out, _ := run(t, "repair-links", "-C", proj, "--mode", "off", "--dry-run"); rc != 0 || !core.Lexists(filepath.Join(proj, ".claude", "skills", "tdd")) {
		t.Fatalf("dry run: rc=%d %s", rc, out)
	}
	if rc, out, errOut := run(t, "repair-links", "-C", proj, "--mode", "off"); rc != 0 {
		t.Fatalf("off: %s %s", out, errOut)
	}
	for _, n := range []string{"tdd", "vitest"} {
		if core.Lexists(filepath.Join(proj, ".claude", "skills", n)) {
			t.Errorf("%s link kept", n)
		}
	}
	if !core.Exists(filepath.Join(proj, ".claude", "skills", "hand-made", "SKILL.md")) {
		t.Error("removed a folder skillman does not manage")
	}
	if mode, _ := core.ClaudeMode(proj); mode != "off" {
		t.Errorf("mode %q", mode)
	}
	// verify, status and new installs need no Claude entries.
	if rc, out, _ := run(t, "verify", proj); rc != 0 {
		t.Errorf("verify: %s", out)
	}
	var preview core.InstallPreview
	runJSON(t, &preview, "add", "review-pr", "-C", proj, "--dry-run")
	if len(preview.Skills) != 1 || len(preview.Skills[0].Targets) != 1 {
		t.Errorf("preview targets: %+v", preview.Skills)
	}
	run(t, "add", "review-pr", "-C", proj)
	if core.Lexists(filepath.Join(proj, ".claude", "skills", "review-pr")) || !core.Exists(filepath.Join(proj, ".agents", "skills", "review-pr", "SKILL.md")) {
		t.Error("an install in off mode linked into .claude/skills")
	}
	if rc, out, _ := run(t, "doctor", proj); strings.Contains(out, ".claude/skills link") {
		t.Errorf("doctor wants Claude links in off mode: rc=%d %s", rc, out)
	}
	// Turning Claude back on links every skill again.
	if rc, out, errOut := run(t, "repair-links", "-C", proj, "--mode", orig); rc != 0 {
		t.Fatalf("back on: %s %s", out, errOut)
	}
	for _, n := range []string{"tdd", "vitest", "review-pr"} {
		if !core.LinkOK(proj, n) || !core.Lexists(filepath.Join(proj, ".claude", "skills", n)) {
			t.Errorf("%s not linked again", n)
		}
	}
	if rc, out, _ := run(t, "verify", proj); rc != 0 {
		t.Errorf("verify after turning Claude on: %s", out)
	}
}

func TestImportFromAnotherGitHost(t *testing.T) {
	_, proj := setup(t)
	repo, _ := fakeUpstream(t) // sets SKILLCORE_GIT_BASE to a file:// base for every host
	base := filepath.Dir(filepath.Dir(repo))
	gl := filepath.Join(base, "gitlab.example", "team", "skills.git")
	os.MkdirAll(gl, 0o755)
	runGit := func(args ...string) {
		t.Helper()
		if b, err := exec.Command("git", append([]string{"-C", gl, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, b)
		}
	}
	runGit("init", "-q", "-b", "main")
	mkskill(t, gl, "gl-skill", "A skill hosted on GitLab")
	os.WriteFile(filepath.Join(gl, "LICENSE"), []byte("MIT\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-qm", "first")

	run(t, "trust", "-C", proj, "--add", "gitlab.example/team")
	var rep importReport
	if rc := runJSON(t, &rep, "add", "https://gitlab.example/team/skills", "-C", proj, "--skill", "gl-skill"); rc != 0 || rep.Repo != "gitlab.example/team/skills" {
		t.Fatalf("add from GitLab: rc=%d %+v", rc, rep)
	}
	src := core.LoadMap(filepath.Join(core.SKILLS, "gl-skill", "SOURCE.json"))
	if src["repo"] != "gitlab.example/team/skills" || !core.Exists(filepath.Join(proj, ".agents", "skills", "gl-skill", "SKILL.md")) {
		t.Errorf("source %v", src)
	}
	// The library can check it for updates like a GitHub skill.
	var upd struct {
		Items []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"items"`
	}
	runJSON(t, &upd, "library", "check")
	found := false
	for _, it := range upd.Items {
		found = found || (it.Name == "gl-skill" && it.Status == "up-to-date")
	}
	if !found {
		t.Errorf("library check: %+v", upd.Items)
	}
}

// Review findings for Phase 3: each case failed before its fix.
func TestPhase3ReviewFindings(t *testing.T) {
	_, proj := setup(t)
	repo, git := fakeUpstream(t)
	commit := git("rev-parse", "HEAD")
	// The library already has example-skill at the locked commit.
	if rc, out, _ := run(t, "import", "acme/skills", "--skill", "example-skill"); rc != 0 {
		t.Fatal(out)
	}
	core.CopyTree(filepath.Join(repo, "skills", "example-skill"), filepath.Join(proj, ".agents", "skills", "example-skill"), nil)
	os.WriteFile(filepath.Join(proj, "skills-lock.json"), []byte(`{"version": 2, "skills": {"example-skill": {"source": "acme/skills",
		"sourceType": "github", "commit": "`+commit+`", "skillPath": "skills/example-skill", "computedHash": "x"}}}`), 0o644)
	var dry lockReport
	runJSON(t, &dry, "import-lock", "-C", proj, "--dry-run")
	if man, _, _ := core.LoadProjectManifest(proj); man.Skills["example-skill"] != nil {
		t.Fatalf("import-lock --dry-run adopted: %+v", dry.Skills)
	}
	if len(dry.Skills) != 1 || !strings.Contains(dry.Skills[0].Project, "would adopt") {
		t.Errorf("dry-run plan: %+v", dry.Skills)
	}

	// adopt and update refuse a source the trust policy excludes.
	run(t, "trust", "-C", proj, "--add", "someone-else")
	if rc, out, _ := run(t, "adopt", "example-skill", "-C", proj); rc == 0 && !strings.Contains(out, "not trusted") {
		t.Errorf("adopted an untrusted skill: %s", out)
	}
	if man, _, _ := core.LoadProjectManifest(proj); man.Skills["example-skill"] != nil {
		t.Error("untrusted skill tracked by adopt")
	}
	run(t, "trust", "-C", proj, "--clear")
	run(t, "adopt", "example-skill", "-C", proj)
	os.WriteFile(filepath.Join(proj, ".agents", "skills", "example-skill", "SKILL.md"), []byte("---\nname: example-skill\ndescription: old\n---\nold\n"), 0o644)
	run(t, "pin", "example-skill", "-C", proj)
	run(t, "unpin", "example-skill", "-C", proj)
	run(t, "trust", "-C", proj, "--add", "someone-else")
	if rc, out, errOut := run(t, "update", "example-skill", "-C", proj, "--force"); !strings.Contains(out+errOut, "not trusted") {
		t.Errorf("update from an untrusted source: rc=%d out=%q err=%q", rc, out, errOut)
	}

	// agents-md does not write through a symlinked folder that leaves the project.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(proj, "docs")); err == nil {
		if rc, _, _ := run(t, "agents-md", "-C", proj, "--file", "docs/AGENTS.md"); rc != 2 || core.Exists(filepath.Join(outside, "AGENTS.md")) {
			t.Errorf("wrote outside the project: rc=%d", rc)
		}
	}
}
