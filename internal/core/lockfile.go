package core

import (
	"encoding/json"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Lock files from other skill managers, read to move a project to skillman:
//   - skills-lock.json (vercel-labs/skills, `npx skills`): {"version": 1|2,
//     "skills": {"<name>": {"source", "sourceType", "skillPath", "commit", "ref", "skillName", …}}}
//   - agents.lock (getsentry/dotagents, TOML): [skills.<name>] with source,
//     resolved_url, resolved_path, commit.

// LockSkill is one skill a lock file pins.
type LockSkill struct {
	Name     string `json:"name"`             // the installed name
	Repo     string `json:"repo,omitempty"`   // owner/repo on GitHub
	Commit   string `json:"commit,omitempty"` // empty: the lock file does not pin one
	Ref      string `json:"ref,omitempty"`
	Path     string `json:"path,omitempty"`          // skill folder in the repository; empty: find it by name
	Upstream string `json:"upstream_name,omitempty"` // the name in the repository, when it was renamed
	Skip     string `json:"skip,omitempty"`          // why the entry cannot be imported
}

// LockFiles are the lock files ReadLock looks for in a project, in order.
var LockFiles = []string{"skills-lock.json", "agents.lock"}

// ReadLock reads a skills-lock.json or agents.lock file.
func ReadLock(file string) ([]LockSkill, error) {
	text, err := ReadText(file)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(file, ".json") {
		return parseSkillsLock(text)
	}
	return parseAgentsLock(text), nil
}

func parseSkillsLock(text string) ([]LockSkill, error) {
	var lock struct {
		Version int `json:"version"`
		Skills  map[string]struct {
			Source     string `json:"source"`
			SourceType string `json:"sourceType"`
			SourceURL  string `json:"sourceUrl"`
			Ref        string `json:"ref"`
			Commit     string `json:"commit"`
			SkillPath  string `json:"skillPath"`
			SkillName  string `json:"skillName"`
		} `json:"skills"`
	}
	if err := json.Unmarshal([]byte(text), &lock); err != nil {
		return nil, errf("skills-lock.json: %v", err)
	}
	if lock.Version < 1 || lock.Version > 2 {
		return nil, errf("skills-lock.json: unsupported version %d (1 and 2 are read)", lock.Version)
	}
	var out []LockSkill
	for _, name := range sortedKeys(lock.Skills) {
		e := lock.Skills[name]
		s := LockSkill{Name: name, Commit: e.Commit, Ref: e.Ref, Path: lockSkillDir(e.SkillPath)}
		if e.SkillName != "" && e.SkillName != name {
			s.Upstream = e.SkillName
		}
		src := e.Source
		if e.SourceURL != "" && !strings.Contains(src, "/") {
			src = e.SourceURL
		}
		switch {
		case e.SourceType != "" && e.SourceType != "github":
			s.Skip = "source type " + e.SourceType + " (only GitHub sources are imported)"
		default:
			if repo, ok := ImportRepo(strings.TrimSuffix(src, ".git")); ok {
				s.Repo = repo
			} else {
				s.Skip = "not a GitHub repository: " + src
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// lockSkillDir turns a skillPath ("skills/knip/SKILL.md" or "skills/knip") into a folder.
func lockSkillDir(p string) string {
	p = strings.Trim(path.Clean(filepath.ToSlash(p)), "/")
	switch {
	case p == "" || p == ".":
		return ""
	case p == "SKILL.md":
		return "."
	case strings.HasSuffix(p, "/SKILL.md"):
		return strings.TrimSuffix(p, "/SKILL.md")
	}
	return p
}

var (
	lockTable = regexp.MustCompile(`^\s*\[\s*skills\.("?)([^"\]]+)("?)\s*\]\s*$`)
	lockValue = regexp.MustCompile(`^\s*([A-Za-z_]+)\s*=\s*("(?:[^"\\]|\\.)*")\s*$`)
)

func parseAgentsLock(text string) []LockSkill {
	var out []LockSkill
	var cur *LockSkill
	vals := map[string]string{}
	flush := func() {
		if cur == nil {
			return
		}
		cur.Commit, cur.Path = vals["commit"], lockSkillDir(vals["resolved_path"])
		if strings.Trim(vals["resolved_path"], "/") == "." {
			cur.Path = "." // the repository root
		}
		src, url := vals["source"], vals["resolved_url"]
		switch {
		case strings.HasPrefix(src, "path:"):
			cur.Skip = "local path source (not imported)"
		default:
			if base, ref, ok := strings.Cut(src, "@"); ok && !strings.Contains(src, "://") {
				src, cur.Ref = base, ref // owner/repo@v1.0.0
			}
			if url == "" {
				url = src
			}
			if repo, ok := ImportRepo(strings.TrimSuffix(url, ".git")); ok {
				cur.Repo = repo
			} else {
				cur.Skip = "not an HTTPS Git repository: " + url
			}
		}
		out = append(out, *cur)
		cur, vals = nil, map[string]string{}
	}
	for _, line := range strings.Split(text, "\n") {
		if m := lockTable.FindStringSubmatch(line); m != nil {
			flush()
			cur = &LockSkill{Name: m[2]}
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "[") {
			flush() // another table, e.g. [subagents.x]
			continue
		}
		if m := lockValue.FindStringSubmatch(line); m != nil && cur != nil {
			if v, err := strconv.Unquote(m[2]); err == nil {
				vals[m[1]] = v
			}
		}
	}
	flush()
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
