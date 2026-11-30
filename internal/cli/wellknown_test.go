package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/hoangisreal/skillman/internal/core"
)

func digestOf(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}

// wellKnownSite serves a v0.2.0 discovery index with a SKILL.md skill, an
// archive skill, a tampered artifact and two entries a client must skip.
func wellKnownSite(t *testing.T) *httptest.Server {
	t.Helper()
	simple := []byte("---\nname: simple\ndescription: Use when testing well-known discovery with a single SKILL.md file.\n---\nSteps.\n")
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{
		"SKILL.md":        "---\nname: bundle\ndescription: Use when testing well-known discovery with an archive.\n---\nSee references/a.md.\n",
		"references/a.md": "reference\n",
	} {
		tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	bundle := buf.Bytes()
	tampered := []byte("---\nname: tampered\ndescription: Use when the digest no longer matches.\n---\nx\n")
	index, _ := json.Marshal(map[string]any{
		"$schema": core.WellKnownSchema,
		"skills": []map[string]string{
			{"name": "simple", "type": "skill-md", "description": "Single file skill.", "url": "/.well-known/agent-skills/simple/SKILL.md", "digest": digestOf(simple)},
			{"name": "bundle", "type": "archive", "description": "Archive skill.", "url": "bundle.tar.gz", "digest": digestOf(bundle)},
			{"name": "tampered", "type": "skill-md", "description": "Changed after indexing.", "url": "tampered/SKILL.md", "digest": digestOf([]byte("old"))},
			{"name": "plugin", "type": "plugin", "description": "Unknown type.", "url": "p.bin", "digest": digestOf([]byte("p"))},
			{"name": "redir", "type": "skill-md", "description": "Redirects to plain HTTP.", "url": "redir/SKILL.md", "digest": digestOf(simple)},
			{"name": "Bad_Name", "type": "skill-md", "description": "Invalid name.", "url": "b/SKILL.md", "digest": digestOf([]byte("b"))},
		},
	})
	files := map[string][]byte{
		"/.well-known/agent-skills/index.json":        index,
		"/.well-known/agent-skills/simple/SKILL.md":   simple,
		"/.well-known/agent-skills/bundle.tar.gz":     bundle,
		"/.well-known/agent-skills/tampered/SKILL.md": tampered,
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/agent-skills/redir/SKILL.md" {
			http.Redirect(w, r, "http://"+r.Host+"/.well-known/agent-skills/simple/SKILL.md", http.StatusFound)
			return
		}
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	old := core.WellKnownClient
	client := srv.Client()
	client.CheckRedirect = old.CheckRedirect // keep the HTTPS-only redirect rule under test
	core.WellKnownClient = client
	t.Cleanup(func() { core.WellKnownClient = old })
	return srv
}

func TestImportFromWellKnownSite(t *testing.T) {
	lib, proj := setup(t)
	srv := wellKnownSite(t)
	host := strings.TrimPrefix(srv.URL, "https://")

	var r importReport
	if rc := runJSON(t, &r, "import", srv.URL, "--list"); rc != 0 {
		t.Fatalf("--list: rc=%d %s", rc, r.Error)
	}
	var names []string
	for _, s := range r.Skills {
		names = append(names, s.Name)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "bundle,redir,simple,tampered" || len(r.Skipped) != 2 || r.Repo != host {
		t.Fatalf("listed %v, skipped %v, repo %s", names, r.Skipped, r.Repo)
	}

	r = importReport{}
	if rc := runJSON(t, &r, "import", srv.URL, "--skill", "simple", "--skill", "bundle"); rc != 0 {
		t.Fatalf("import: rc=%d %s %+v", rc, r.Error, r.Library)
	}
	if !core.IsFile(filepath.Join(lib, "skills", "bundle", "references", "a.md")) {
		t.Error("archive contents not imported")
	}
	src := core.LoadMap(filepath.Join(lib, "skills", "simple", "SOURCE.json"))
	if src["repo"] != host || !strings.HasPrefix(src["digest"].(string), "sha256:") || src["well_known"] != srv.URL+"/.well-known/agent-skills/index.json" {
		t.Errorf("SOURCE.json = %v", src)
	}
	if _, hasSub := src["subpath"]; hasSub {
		t.Error("a website source must not look like a Git upstream to update checks")
	}

	r = importReport{}
	if rc := runJSON(t, &r, "import", srv.URL, "--skill", "tampered"); rc != 1 || len(r.Library) != 1 || !strings.Contains(r.Library[0].Detail, "digest mismatch") {
		t.Errorf("tampered artifact: rc=%d %+v", rc, r.Library)
	}
	if core.Exists(filepath.Join(lib, "skills", "tampered")) {
		t.Error("tampered skill reached the library")
	}

	r = importReport{}
	if rc := runJSON(t, &r, "import", srv.URL, "--skill", "redir"); rc != 1 || len(r.Library) != 1 || !strings.Contains(r.Library[0].Detail, "not HTTPS") {
		t.Errorf("https->http redirect: rc=%d %+v", rc, r.Library)
	}

	r = importReport{}
	if rc := runJSON(t, &r, "import", srv.URL, "--skill", "simple"); rc != 0 || r.Library[0].Action != "reused" {
		t.Errorf("re-import: rc=%d %+v", rc, r.Library)
	}

	if rc, out, errOut := run(t, "add", srv.URL, "-C", proj, "--skill", "simple"); rc != 0 {
		t.Fatalf("add site: rc=%d %s %s", rc, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(core.Dest(proj, "simple"), "SKILL.md")); err != nil {
		t.Errorf("not installed in the project: %v", err)
	}
	if rc, _, _ := run(t, "import", srv.URL, "--commit", "abcdef1", "--list"); rc == 0 {
		t.Error("--commit accepted for a website source")
	}
}

func TestWellKnownApplyArgsPinDigest(t *testing.T) {
	_, proj := setup(t)
	srv := wellKnownSite(t)

	var r importReport
	if rc := runJSON(t, &r, "import", srv.URL, "--skill", "simple", "-C", proj, "--dry-run"); rc != 0 {
		t.Fatalf("dry-run: rc=%d %s", rc, r.Error)
	}
	want := "simple=" + r.Skills[0].Digest
	if !strings.HasPrefix(r.Skills[0].Digest, "sha256:") || !strings.Contains(strings.Join(r.ApplyArgs, " "), "--digest "+want) {
		t.Fatalf("apply args do not pin the digest: %v", r.ApplyArgs)
	}

	bad := "simple=sha256:" + strings.Repeat("0", 64)
	r = importReport{}
	if rc := runJSON(t, &r, "import", srv.URL, "--skill", "simple", "--digest", bad, "-C", proj); rc != 1 || !strings.Contains(r.Error, "changed since it was reviewed") {
		t.Fatalf("changed digest accepted: rc=%d %s", rc, r.Error)
	}
	if core.Exists(filepath.Join(core.Dest(proj, "simple"), "SKILL.md")) {
		t.Fatal("refused import still installed the skill")
	}
	if rc, _, errOut := run(t, "import", srv.URL, "--skill", "bundle", "--digest", want); rc == 0 {
		t.Errorf("--digest for an unselected skill accepted: %s", errOut)
	}
	r = importReport{}
	if rc := runJSON(t, &r, "import", srv.URL, "--skill", "simple", "--digest", want, "-C", proj); rc != 0 {
		t.Fatalf("replay with matching digest: rc=%d %s", rc, r.Error)
	}
}

func TestTrustSiteHost(t *testing.T) {
	_, proj := setup(t)
	srv := wellKnownSite(t)
	host := strings.TrimPrefix(srv.URL, "https://")

	if rc, _, _ := run(t, "trust", "-C", proj, "--add", "anthropics"); rc != 0 {
		t.Fatal("trust --add anthropics failed")
	}
	if rc, _, _ := run(t, "add", srv.URL, "-C", proj, "--skill", "simple"); rc == 0 {
		t.Fatal("untrusted site installed")
	}
	if rc, out, errOut := run(t, "trust", "-C", proj, "--add", host); rc != 0 {
		t.Fatalf("trust --add %s: %s %s", host, out, errOut)
	}
	if rc, out, errOut := run(t, "add", srv.URL, "-C", proj, "--skill", "simple"); rc != 0 {
		t.Fatalf("trusted site refused: %s %s", out, errOut)
	}
}
