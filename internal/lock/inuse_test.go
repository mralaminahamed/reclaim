package lock

import (
	"testing"

	"github.com/mralaminahamed/reclaim/internal/unit"
)

func lockedBy(t *testing.T, path string, apply func(*unit.Registry)) string {
	t.Helper()
	r := unit.NewRegistry()
	r.Add(&unit.Unit{ID: "u", Kind: unit.KindPaths, Paths: []string{path}})
	apply(r)
	u, _ := r.Get("u")
	return u.LockedBy
}

// npx and uvx run programs out of their own cache. Deleting it under them
// breaks whatever they are serving.
func TestInUseLocksACacheAProgramRunsFrom(t *testing.T) {
	procs := []Process{{PID: 9, Cmd: "node /Users/u/.npm/_npx/053a/node_modules/x/main.js"}}
	for path, want := range map[string]string{
		"/Users/u/.npm/_npx":     "node",
		"/Users/u/.npm/_np":      "",
		"/Users/u/.npm/_cacache": "",
	} {
		got := lockedBy(t, path, func(r *unit.Registry) { InUse(r, procs) })
		if got != want {
			t.Errorf("%s locked by %q, want %q", path, got, want)
		}
	}
}

func TestMacAppsLocksTheFoldersOfARunningApp(t *testing.T) {
	procs := []Process{{PID: 9, Cmd: "/Applications/GitHub Desktop.app/Contents/MacOS/GitHub Desktop"}}
	for path, want := range map[string]string{
		"/Users/u/Library/Application Support/GitHub Desktop/Cache": "GitHub Desktop",
		"/Users/u/Library/Caches/GitHub Desktop":                    "GitHub Desktop",
		"/Users/u/Library/Application Support/Notion/Cache":         "",
	} {
		got := lockedBy(t, path, func(r *unit.Registry) { Apply(r, MacApps("/Users/u", procs), procs) })
		if got != want {
			t.Errorf("%s locked by %q, want %q", path, got, want)
		}
	}
}

// The table was written on Linux: on a Mac it matched neither the app bundles
// nor ~/Library, and a running browser's cache was offered as free to delete.
func TestDefaultRulesCoverMacBundles(t *testing.T) {
	for _, tc := range []struct{ cmd, path, want string }{
		{"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser", "Library/Caches/BraveSoftware", "brave"},
		{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "Library/Caches/Google", "chrome"},
		{"/Applications/Google Chrome for Testing.app/Contents/MacOS/x", "Library/Caches/Google", ""},
		{"/Applications/Firefox.app/Contents/MacOS/firefox", "Library/Caches/Firefox", "firefox"},
		{"/Applications/PhpStorm.app/Contents/MacOS/phpstorm", "Library/Caches/JetBrains", "jetbrains-ide"},
		{"/Applications/Android Studio.app/Contents/MacOS/studio", ".gradle/caches", "android-studio"},
		{"/Applications/Visual Studio Code.app/Contents/MacOS/Electron", "Library/Application Support/Code/Cache", "vscode"},
		{"/Applications/Xcode.app/Contents/MacOS/Xcode", "Library/Developer/Xcode/DerivedData", "xcode"},
	} {
		procs := []Process{{PID: 9, Cmd: tc.cmd}}
		got := lockedBy(t, "/Users/u/"+tc.path, func(r *unit.Registry) { Apply(r, DefaultRules("/Users/u"), procs) })
		if got != tc.want {
			t.Errorf("%s with %s running: locked by %q, want %q", tc.path, tc.cmd, got, tc.want)
		}
	}
}
