package cli

import (
	"path/filepath"
	"strings"

	"github.com/hoangisreal/skillman/internal/core"
)

func cmdAgentsMD(a *Args) int {
	d, err := projectDir(a, true)
	if err != nil {
		return fail(err)
	}
	file := a.Str("file", "AGENTS.md")
	if filepath.IsAbs(file) || !filepath.IsLocal(file) {
		return usage("--file takes a path inside the project, such as AGENTS.md")
	}
	path := filepath.Join(d, file)
	if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		if rel, err := filepath.Rel(d, dir); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return usage("--file leads outside the project through a symlink")
		}
	}
	if core.IsSymlink(path) {
		return usage(path + " is a symlink; refusing to write through it")
	}
	out, changed, err := core.SyncAgentsMD(d, file)
	if err != nil {
		return fail(err)
	}
	if a.Has("check") {
		if a.Has("json") {
			printJSON(map[string]any{"file": path, "up_to_date": !changed})
		} else if changed {
			outf("%s is out of date: run skillman agents-md -C %s\n", path, d)
		} else {
			outf("%s is up to date\n", path)
		}
		if changed {
			return 1
		}
		return 0
	}
	if changed {
		if err := core.AtomicWrite(path, []byte(out)); err != nil {
			return fail(err)
		}
	}
	if a.Has("json") {
		printJSON(map[string]any{"file": path, "changed": changed})
	} else if changed {
		outf("updated the skill list in %s\n", path)
	} else {
		outf("%s already lists the current skills\n", path)
	}
	return 0
}
