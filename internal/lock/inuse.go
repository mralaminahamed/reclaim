package lock

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mralaminahamed/reclaim/internal/unit"
)

// InUse locks every path unit that a running process names in its command
// line: a program started from inside a cache (npx, uvx, a downloaded browser)
// or one that was handed a file there. No table can list these.
func InUse(r *unit.Registry, procs []Process) {
	for _, u := range r.All() {
		if u.LockedBy != "" || u.Kind != unit.KindPaths {
			continue
		}
		for _, p := range procs {
			if namesPathIn(p.Cmd, u.Paths) {
				u.LockedBy, u.PID = program(p.Cmd), p.PID
				break
			}
		}
	}
}

func namesPathIn(cmd string, paths []string) bool {
	for _, p := range paths {
		if strings.Contains(cmd, filepath.Clean(p)+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func program(cmd string) string {
	if m := macApp.FindStringSubmatch(cmd); m != nil {
		return m[1]
	}
	first, _, _ := strings.Cut(cmd, " ")
	return filepath.Base(first)
}

// macApp captures the bundle name of a running macOS app.
var macApp = regexp.MustCompile(`/([^/]+)\.app/Contents/MacOS/`)

// MacApps returns a rule for each running app bundle, rooted at the folders
// macOS apps name after themselves. It covers the apps DefaultRules has never
// heard of; those that use another folder name need an entry there.
func MacApps(home string, procs []Process) []Rule {
	var rules []Rule
	seen := map[string]bool{}
	for _, p := range procs {
		m := macApp.FindStringSubmatch(p.Cmd)
		if m == nil || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		lib := filepath.Join(home, "Library")
		rules = append(rules, Rule{
			Name:    m[1],
			Pattern: regexp.MustCompile(regexp.QuoteMeta("/" + m[1] + ".app/Contents/MacOS/")),
			Roots: []string{filepath.Join(lib, "Application Support", m[1]),
				filepath.Join(lib, "Caches", m[1]), filepath.Join(lib, "Logs", m[1])},
		})
	}
	return rules
}
