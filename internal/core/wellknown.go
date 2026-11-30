package core

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Agent Skills discovery via well-known URIs (cloudflare/agent-skills-discovery-rfc
// v0.2.0): a site publishes /.well-known/agent-skills/index.json listing each
// skill's artifact (a SKILL.md or a .tar.gz/.zip of the skill folder) with a
// SHA-256 digest. Every artifact is verified before it is unpacked.

// WellKnownSchema is the only index schema skillman reads.
const WellKnownSchema = "https://schemas.agentskills.io/discovery/0.2.0/schema.json"

const (
	wellKnownPath     = "/.well-known/agent-skills/"
	maxIndexBytes     = 4 << 20
	maxArtifactBytes  = 50 << 20
	maxUnpackedBytes  = 200 << 20
	maxUnpackedFiles  = 5000
	wellKnownTimeout  = 2 * time.Minute
	wellKnownUserAgnt = "skillman (agent-skills-discovery 0.2.0)"
)

// WellKnownClient fetches indexes and artifacts. Redirects must stay on HTTPS.
var WellKnownClient = &http.Client{
	Timeout: wellKnownTimeout,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errf("refusing redirect to %s (not HTTPS)", req.URL.Redacted())
		}
		if len(via) >= 10 {
			return errf("too many redirects")
		}
		return nil
	},
}

var wellKnownDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// specName is the Agent Skills name rule: 1-64 lowercase letters, digits and
// single hyphens, not at either end.
var specName = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// wellKnownEntry is one skill in a discovery index.
type wellKnownEntry struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Digest      string `json:"digest"`
}

// WellKnownIndex returns the discovery index URL and the host (the source id
// used for trust and provenance) for https://host, https://host/.well-known/agent-skills/
// or the index URL itself.
func WellKnownIndex(source string) (index, host string, ok bool) {
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !IsSiteHost(u.Host) {
		return "", "", false
	}
	switch strings.TrimSuffix(u.Path, "/") {
	case "", "/.well-known/agent-skills", "/.well-known/agent-skills/index.json":
	default:
		return "", "", false
	}
	host = strings.ToLower(u.Host)
	return "https://" + host + wellKnownPath + "index.json", host, true
}

// IsSiteHost reports whether s is a bare host name (with an optional port),
// the trust entry for a website source.
func IsSiteHost(s string) bool {
	h, port, hasPort := strings.Cut(strings.ToLower(s), ":")
	if hasPort && !digits.MatchString(port) {
		return false
	}
	// Bare "localhost" is also a valid GitHub owner name; with a port it cannot be.
	return hostName.MatchString(h) || (h == "localhost" && hasPort) || ipv4.MatchString(h)
}

var digits = regexp.MustCompile(`^[0-9]{1,5}$`)

var ipv4 = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)

// IsWellKnownSource reports whether source names a site that publishes skills
// through the well-known discovery index.
func IsWellKnownSource(source string) bool {
	_, _, ok := WellKnownIndex(source)
	return ok
}

func wellKnownGet(raw string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", wellKnownUserAgnt)
	resp, err := WellKnownClient.Do(req)
	if err != nil {
		return nil, "", errf("cannot fetch %s: %v", raw, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", errf("cannot fetch %s: HTTP %d", raw, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", errf("cannot read %s: %v", raw, err)
	}
	if int64(len(b)) > limit {
		return nil, "", errf("%s is larger than %d MB", raw, limit>>20)
	}
	return b, resp.Header.Get("Content-Type"), nil
}

// discoverWellKnown reads a discovery index. Entries with an unknown type, an
// invalid name, digest or URL are skipped and reported in Skipped.
func discoverWellKnown(index, host string) (ImportSource, error) {
	r := ImportSource{Repo: host, Subpath: ".", Index: index, Skills: []ImportSkill{}, wellKnown: map[string]wellKnownEntry{}}
	b, _, err := wellKnownGet(index, maxIndexBytes)
	if err != nil {
		return r, err
	}
	var doc struct {
		Schema *string          `json:"$schema"`
		Skills []wellKnownEntry `json:"skills"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return r, errf("%s is not a skills index: %v", index, err)
	}
	switch {
	case doc.Schema == nil:
		return r, errf("%s has no $schema (a v0.1.0 index); skillman reads only %s", index, WellKnownSchema)
	case *doc.Schema != WellKnownSchema:
		return r, errf("%s uses schema %q; skillman reads only %s", index, *doc.Schema, WellKnownSchema)
	}
	base, _ := url.Parse(index)
	for _, e := range doc.Skills {
		skip := func(why string) { r.Skipped = append(r.Skipped, e.Name+": "+why) }
		ref, err := url.Parse(e.URL)
		switch {
		case !specName.MatchString(e.Name) || len(e.Name) > 64:
			skip("invalid skill name")
			continue
		case e.Type != "skill-md" && e.Type != "archive":
			skip(fmt.Sprintf("unknown type %q", e.Type))
			continue
		case !wellKnownDigest.MatchString(e.Digest):
			skip("missing or invalid sha256 digest")
			continue
		case err != nil || e.URL == "":
			skip("invalid url")
			continue
		case r.wellKnown[e.Name].Name != "":
			skip("listed twice")
			continue
		}
		e.URL = base.ResolveReference(ref).String()
		if !strings.HasPrefix(e.URL, "https://") {
			skip("url is not HTTPS")
			continue
		}
		r.wellKnown[e.Name] = e
		r.Skills = append(r.Skills, ImportSkill{Name: e.Name, Path: e.URL, Description: collapseWS(e.Description), Digest: e.Digest})
	}
	if len(r.Skills) == 0 {
		return r, errf("no skills found at %s", index)
	}
	return r, nil
}

// materializeWellKnown downloads one artifact, verifies its digest and stages
// the skill folder with a SOURCE.json, as Materialize does for Git sources.
func materializeWellKnown(src ImportSource, e wellKnownEntry, dest string) (string, []string, error) {
	data, ctype, err := wellKnownGet(e.URL, maxArtifactBytes)
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(data)
	if got := "sha256:" + hex.EncodeToString(sum[:]); got != e.Digest {
		return "", nil, errf("digest mismatch for %s: index says %s, download is %s (not imported)", e.URL, e.Digest, got)
	}
	os.MkdirAll(CACHE, 0o755)
	work, err := os.MkdirTemp(CACHE, "wk-")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(work)
	wt := filepath.Join(work, "wt")
	os.Mkdir(wt, 0o755)
	var mods []string
	if e.Type == "skill-md" {
		if err := os.WriteFile(filepath.Join(wt, "SKILL.md"), data, 0o644); err != nil {
			return "", nil, err
		}
	} else {
		dropped, err := unpackArchive(data, archiveFormat(ctype, e.URL), wt)
		if err != nil {
			return "", nil, errf("%s: %v", e.URL, err)
		}
		if len(dropped) > 0 {
			if len(dropped) > 5 {
				dropped = dropped[:5]
			}
			mods = append(mods, fmt.Sprintf("dropped %d symlink(s): %s", len(dropped), strings.Join(dropped, ", ")))
		}
	}
	md := filepath.Join(wt, "SKILL.md")
	if !IsFile(md) || IsSymlink(md) {
		return "", nil, errf("%s has no SKILL.md at its root", e.URL)
	}
	staged := filepath.Join(work, "out")
	if err := CopyTree(wt, staged, importIgnore); err != nil {
		return "", nil, err
	}
	smd := filepath.Join(staged, "SKILL.md")
	text, _ := ReadText(smd)
	if t2, msg, changed := renameFrontmatter(text, dest); changed {
		os.WriteFile(smd, []byte(t2), 0o644)
		mods = append(mods, msg)
	}
	s := NewOMap()
	s.Set("repo", src.Repo)
	s.Set("well_known", src.Index)
	s.Set("url", e.URL)
	s.Set("type", e.Type)
	s.Set("digest", e.Digest)
	s.Set("fetched_at", Now())
	s.Set("tier", "community")
	s.Set("license_review_required", true)
	if len(mods) > 0 {
		s.Set("local_modifications", mods)
	}
	if err := WriteJSON(filepath.Join(staged, "SOURCE.json"), s); err != nil {
		return "", nil, err
	}
	final, err := os.MkdirTemp(CACHE, "staged-"+dest+"-")
	if err != nil {
		return "", nil, err
	}
	os.Remove(final)
	if err := Move(staged, final); err != nil {
		return "", nil, err
	}
	return final, mods, nil
}

// archiveFormat picks "tgz" or "zip" from the Content-Type, falling back to
// the URL extension when the type is missing or generic.
func archiveFormat(ctype, raw string) string {
	mt, _, _ := mime.ParseMediaType(ctype)
	switch mt {
	case "application/gzip", "application/x-gzip", "application/x-tar+gzip", "application/x-gtar", "application/x-compressed-tar":
		return "tgz"
	case "application/zip", "application/x-zip-compressed":
		return "zip"
	}
	p := raw
	if u, err := url.Parse(raw); err == nil {
		p = u.Path
	}
	switch p = strings.ToLower(p); {
	case strings.HasSuffix(p, ".tar.gz"), strings.HasSuffix(p, ".tgz"):
		return "tgz"
	case strings.HasSuffix(p, ".zip"):
		return "zip"
	}
	return ""
}

// archiveName validates an archive member path: relative, no "..", no
// backslashes or NUL. It returns the cleaned slash path ("" for the root).
func archiveName(name string) (string, error) {
	if strings.ContainsAny(name, "\\\x00") || path.IsAbs(name) || (len(name) > 1 && name[1] == ':') {
		return "", errf("unsafe path %q in archive", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return "", errf("path traversal %q in archive", name)
		}
	}
	clean := path.Clean(name)
	if clean == "." {
		return "", nil
	}
	return clean, nil
}

// unpackArchive extracts regular files and folders into dir. Archives with an
// absolute or traversing path are rejected; symlinks and hard links are
// dropped, so nothing can point outside the skill. It returns the dropped links.
func unpackArchive(data []byte, format, dir string) ([]string, error) {
	var dropped []string
	total, files := int64(0), 0
	// Every entry counts, so an archive of only folders or links is bounded too.
	count := func() error {
		if files++; files > maxUnpackedFiles {
			return errf("more than %d files", maxUnpackedFiles)
		}
		return nil
	}
	write := func(name string, mode os.FileMode, r io.Reader) error {
		if err := count(); err != nil {
			return err
		}
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		perm := os.FileMode(0o644)
		if mode&0o111 != 0 {
			perm = 0o755
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if err != nil {
			return err
		}
		n, err := io.Copy(f, io.LimitReader(r, maxUnpackedBytes-total+1))
		f.Close()
		if total += n; err == nil && total > maxUnpackedBytes {
			err = errf("unpacks to more than %d MB", maxUnpackedBytes>>20)
		}
		return err
	}
	switch format {
	case "tgz":
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		// Bound the decompressed stream, tar headers and padding included.
		lr := &io.LimitedReader{R: gz, N: 2 * maxUnpackedBytes}
		tr := tar.NewReader(lr)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				if lr.N == 0 { // the cap cut the stream on a header boundary, not a real end
					return nil, errf("unpacks to more than %d MB", 2*maxUnpackedBytes>>20)
				}
				break
			}
			if err != nil {
				return nil, err
			}
			name, err := archiveName(h.Name)
			if err != nil {
				return nil, err
			}
			switch {
			case name == "":
			case h.Typeflag == tar.TypeDir:
				if err := count(); err != nil {
					return nil, err
				}
				if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(name)), 0o755); err != nil {
					return nil, err
				}
			case h.Typeflag == tar.TypeSymlink || h.Typeflag == tar.TypeLink:
				if err := count(); err != nil {
					return nil, err
				}
				dropped = append(dropped, name)
			case h.Typeflag == tar.TypeReg:
				if err := write(name, os.FileMode(h.Mode), tr); err != nil {
					return nil, err
				}
			}
		}
	case "zip":
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			name, err := archiveName(f.Name)
			if err != nil {
				return nil, err
			}
			mode := f.Mode()
			switch {
			case name == "":
			case mode.IsDir():
				if err := count(); err != nil {
					return nil, err
				}
				if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(name)), 0o755); err != nil {
					return nil, err
				}
			case mode&os.ModeSymlink != 0:
				if err := count(); err != nil {
					return nil, err
				}
				dropped = append(dropped, name)
			case mode.IsRegular():
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				err = write(name, mode, rc)
				rc.Close()
				if err != nil {
					return nil, err
				}
			}
		}
	default:
		return nil, errf("unknown archive format (expected .tar.gz or .zip)")
	}
	return dropped, nil
}
