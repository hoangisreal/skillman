package core

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Dependencies outside JavaScript, read without a TOML parser: the manifests'
// dependency lists are simple enough for line rules, and a missed entry only
// costs a recommendation signal.

var (
	tomlHeader   = regexp.MustCompile(`^\s*\[\[?([^\]]+)\]\]?\s*$`)
	tomlKey      = regexp.MustCompile(`^\s*["']?([A-Za-z0-9_.\-]+)["']?\s*=`)
	quotedName   = regexp.MustCompile(`["']([A-Za-z0-9][A-Za-z0-9_.\-]*)`)
	reqLine      = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9_.\-]*)`)
	goRequire    = regexp.MustCompile(`^\s*(?:require\s+)?([A-Za-z0-9.\-_~]+(?:/[A-Za-z0-9.\-_~]+)+)\s+v\d`)
	gemLine      = regexp.MustCompile(`^\s*gem\s+["']([A-Za-z0-9_.\-]+)["']`)
	versionedSeg = regexp.MustCompile(`^v\d+$`)
)

// normalizeDep lowercases a package name and treats _ and . like - (PEP 503).
func normalizeDep(n string) string {
	return strings.ToLower(strings.NewReplacer("_", "-", ".", "-").Replace(n))
}

// ecosystemDependencies adds Python, Go, Rust, PHP and Ruby dependencies to deps
// and reports whether any of those manifests exist.
func ecosystemDependencies(d string, files []string, deps map[string]string) bool {
	found := false
	for _, f := range files {
		base := path.Base(f)
		var names []string
		switch {
		case base == "pyproject.toml":
			names = tomlDependencies(d, f, func(section string) bool {
				return section == "project" || strings.Contains(section, "dependencies") || section == "dependency-groups" || section == "tool.uv"
			}, true)
		case strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt"):
			names = lineDependencies(d, f, reqLine, "#-")
		case base == "Cargo.toml":
			names = tomlDependencies(d, f, func(section string) bool { return strings.HasSuffix(section, "dependencies") }, false)
		case base == "go.mod":
			for _, m := range lineDependencies(d, f, goRequire, "/") {
				// github.com/gin-gonic/gin -> gin, gorm.io/gorm -> gorm, .../v5 -> the segment before it
				segs := strings.Split(m, "/")
				last := segs[len(segs)-1]
				if versionedSeg.MatchString(last) && len(segs) > 1 {
					last = segs[len(segs)-2]
				}
				names = append(names, last)
			}
		case base == "composer.json":
			names = composerDependencies(d, f)
		case base == "Gemfile":
			names = lineDependencies(d, f, gemLine, "#")
		default:
			continue
		}
		found = true
		for _, n := range names {
			setDep(deps, normalizeDep(n), f)
		}
	}
	return found
}

func readSmall(d, f string) string {
	b, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(f)))
	if err != nil || len(b) > 2_000_000 {
		return ""
	}
	return string(b)
}

// lineDependencies returns the first capture of rx on each line; lines starting
// with a character in skip are ignored.
func lineDependencies(d, f string, rx *regexp.Regexp, skip string) []string {
	var out []string
	for _, line := range strings.Split(readSmall(d, f), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.ContainsRune(skip, rune(t[0])) {
			continue
		}
		if m := rx.FindStringSubmatch(line); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

// tomlDependencies reads the keys of dependency tables ([dependencies],
// [tool.poetry.dependencies]) and, when arrays is set, the quoted names in
// dependency arrays (PEP 621 `dependencies = ["fastapi>=0.1"]`, optional
// dependencies, dependency groups).
func tomlDependencies(d, f string, wanted func(section string) bool, arrays bool) []string {
	var out []string
	section, inArray := "", false
	names := func(s string) {
		for _, m := range quotedName.FindAllStringSubmatch(s, -1) {
			out = append(out, m[1])
		}
	}
	for _, line := range strings.Split(readSmall(d, f), "\n") {
		if i := strings.Index(line, "#"); i >= 0 && !strings.ContainsAny(line[:i], `"'`) {
			line = line[:i]
		}
		if inArray {
			end := strings.Index(line, "]")
			if end < 0 {
				names(line)
				continue
			}
			names(line[:end])
			inArray = false
			continue
		}
		if m := tomlHeader.FindStringSubmatch(line); m != nil {
			section = strings.TrimSpace(m[1])
			continue
		}
		if !wanted(section) {
			continue
		}
		m := tomlKey.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		key, value := m[1], line[strings.Index(line, "=")+1:]
		arraySection := section == "dependency-groups" || section == "project.optional-dependencies"
		switch {
		case arrays && ((section == "project" && key == "dependencies") || (section == "tool.uv" && key == "dev-dependencies") || arraySection):
			if i := strings.Index(value, "["); i >= 0 {
				value = value[i+1:]
				end := strings.Index(value, "]")
				if end < 0 {
					inArray = true
				} else {
					value = value[:end]
				}
				names(value)
			}
		case section != "project" && section != "tool.uv" && !arraySection && key != "python":
			out = append(out, key)
		}
	}
	return out
}

func composerDependencies(d, f string) []string {
	var c struct {
		Require    map[string]string `json:"require"`
		RequireDev map[string]string `json:"require-dev"`
	}
	if json.Unmarshal([]byte(readSmall(d, f)), &c) != nil {
		return nil
	}
	var out []string
	for _, m := range []map[string]string{c.Require, c.RequireDev} {
		for name := range m {
			if !strings.Contains(name, "/") {
				continue // php, ext-json
			}
			vendor, pkg, _ := strings.Cut(name, "/")
			out = append(out, name, vendor, pkg) // laravel/framework -> laravel
		}
	}
	return out
}
