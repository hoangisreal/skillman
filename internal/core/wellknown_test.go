package core

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestWellKnownIndex(t *testing.T) {
	for src, want := range map[string]string{
		"https://Example.com":                                     "https://example.com/.well-known/agent-skills/index.json",
		"https://example.com/":                                    "https://example.com/.well-known/agent-skills/index.json",
		"https://example.com/.well-known/agent-skills/":           "https://example.com/.well-known/agent-skills/index.json",
		"https://example.com/.well-known/agent-skills/index.json": "https://example.com/.well-known/agent-skills/index.json",
		"https://127.0.0.1:8443":                                  "https://127.0.0.1:8443/.well-known/agent-skills/index.json",
		"http://example.com":                                      "",
		"https://example.com/docs":                                "",
		"https://github.com/acme/skills":                          "",
		"https://example.com/?q=1":                                "",
		"https://user@example.com":                                "",
		"https://example.com/.well-known/skills/index.json":       "",
		"acme/skills":                                             "",
		"https://intranet":                                        "",
		"https://intranet/.well-known/agent-skills/":              "",
		"https://localhost:8443":                                  "https://localhost:8443/.well-known/agent-skills/index.json",
	} {
		got, _, _ := WellKnownIndex(src)
		if got != want {
			t.Errorf("WellKnownIndex(%q) = %q, want %q", src, got, want)
		}
	}
	for s, want := range map[string]bool{"developers.cloudflare.com": true, "127.0.0.1:8443": true, "localhost": false, "localhost:8443": true, "acme": false, "acme/x": false, "a.com:x": false} {
		if IsSiteHost(s) != want {
			t.Errorf("IsSiteHost(%q) = %v", s, !want)
		}
	}
}

type member struct {
	name, body string
	typ        byte
	mode       int64
}

func tgz(t *testing.T, ms ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, m := range ms {
		h := &tar.Header{Name: m.name, Typeflag: m.typ, Mode: m.mode, Size: int64(len(m.body))}
		if m.typ == tar.TypeSymlink {
			h.Linkname, h.Size = m.body, 0
		}
		if m.typ == tar.TypeDir {
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			tw.Write([]byte(m.body))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestUnpackArchive(t *testing.T) {
	good := tgz(t,
		member{"./", "", tar.TypeDir, 0o755},
		member{"./SKILL.md", "---\nname: s\n---\n", tar.TypeReg, 0o644},
		member{"references/a.md", "ref", tar.TypeReg, 0o644},
		member{"scripts/run.sh", "echo", tar.TypeReg, 0o755},
		member{"escape", "../../etc/passwd", tar.TypeSymlink, 0o777},
	)
	d := t.TempDir()
	dropped, err := unpackArchive(good, "tgz", d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(dropped, ",") != "escape" || Lexists(filepath.Join(d, "escape")) {
		t.Errorf("symlink not dropped: %v", dropped)
	}
	// Windows has no executable bit to keep.
	if st, err := os.Stat(filepath.Join(d, "scripts", "run.sh")); err != nil || (runtime.GOOS != "windows" && st.Mode()&0o111 == 0) {
		t.Errorf("executable bit lost: %v", err)
	}
	if !IsFile(filepath.Join(d, "references", "a.md")) || !IsFile(filepath.Join(d, "SKILL.md")) {
		t.Error("files missing")
	}
	for name, data := range map[string][]byte{
		"traversal": tgz(t, member{"../evil.sh", "x", tar.TypeReg, 0o644}),
		"nested":    tgz(t, member{"a/../../evil.sh", "x", tar.TypeReg, 0o644}),
		"absolute":  tgz(t, member{"/etc/evil", "x", tar.TypeReg, 0o644}),
	} {
		if _, err := unpackArchive(data, "tgz", t.TempDir()); err == nil {
			t.Errorf("%s archive accepted", name)
		}
	}
	var links []member
	for i := 0; i <= maxUnpackedFiles; i++ {
		links = append(links, member{"l" + strconv.Itoa(i), "x", tar.TypeSymlink, 0o777})
	}
	if _, err := unpackArchive(tgz(t, links...), "tgz", t.TempDir()); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Errorf("archive of only links is unbounded: %v", err)
	}
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	w, _ := zw.Create("SKILL.md")
	w.Write([]byte("---\nname: z\n---\n"))
	w, _ = zw.Create("../x")
	w.Write([]byte("x"))
	zw.Close()
	if _, err := unpackArchive(zbuf.Bytes(), "zip", t.TempDir()); err == nil || !strings.Contains(err.Error(), "traversal") {
		t.Errorf("zip traversal: %v", err)
	}
	if f := archiveFormat("application/octet-stream", "https://x/s.tar.gz"); f != "tgz" {
		t.Errorf("format by extension = %q", f)
	}
	if f := archiveFormat("application/zip", "https://x/s"); f != "zip" {
		t.Errorf("format by type = %q", f)
	}
}
