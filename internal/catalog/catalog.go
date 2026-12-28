// Package catalog is the table of things worth reclaiming.
//
// Everything here is data. A unit is registered only when its path actually
// exists or its tool is actually installed, so the report never lists things
// this machine does not have.
package catalog

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mralaminahamed/reclaim/internal/runner"
	"github.com/mralaminahamed/reclaim/internal/unit"
)

// Env is the machine the catalog is built against. Injecting it keeps the
// catalog testable against a fixture home rather than the real one.
type Env struct {
	Home string
	// Has reports whether a binary is on PATH.
	Has func(bin string) bool
	// Docker lists what docker would remove. Nil or failing means the
	// container unit is not offered: what cannot be listed cannot be
	// previewed.
	Docker func() (DockerState, error)
	// Podman is Docker's rootless/daemonless sibling, listed the same way.
	Podman func() (PodmanState, error)
	// Getenv reads the environment, where tools are told their caches have
	// moved. Nil reads as an empty environment.
	Getenv func(string) string
	// Ollama lists the models the ollama server holds. Nil or failing means
	// the models unit is not offered.
	Ollama func() ([]OllamaModel, error)
	// TmpRoots are scratch directories swept for the user's leftovers, and
	// TmpIdle how long an entry must be untouched to be taken. No roots or
	// no idle period means nothing is swept.
	TmpRoots []string
	TmpIdle  time.Duration
}

// DefaultEnv returns an Env describing this machine.
func DefaultEnv(home string) Env {
	return Env{Home: home, Has: func(bin string) bool {
		_, err := exec.LookPath(bin)
		return err == nil
	}, Docker: dockerState, Podman: podmanState, Getenv: os.Getenv, Ollama: ollamaList,
		TmpRoots: tmpRoots(os.Getenv), TmpIdle: tmpIdle(os.Getenv)}
}

type builder struct {
	env Env
	r   *unit.Registry
}

// Build assembles the unit registry for this machine.
func Build(env Env) *unit.Registry {
	b := &builder{env: env, r: unit.NewRegistry()}

	// Tier 0: a package manager's own cache-clean command. Safer than any rm we
	// could write, because the tool knows its own layout.
	//
	// Where a tool can trim -- drop only what nothing uses any more -- the trim
	// is the free unit and the wipe costs a re-download of everything still in
	// use, so it sits a tier up. A run aimed at a target then stops at the
	// trim when the trim is enough.
	b.cmd("npm-verify", "npm cache verify", "npm", "npm cache verify")
	b.cmd("uv-prune", "uv cache prune", "uv", "uv cache prune")
	b.cmdAt("npm-native", "npm cache clean", "npm", "npm cache clean --force", unit.TierPkgCache)
	b.cmd("pnpm-native", "pnpm store prune", "pnpm", "pnpm store prune")
	b.cmd("yarn-native", "yarn cache clean", "yarn", "yarn cache clean")
	b.cmd("bun-native", "bun cache rm", "bun", "bun pm cache rm")
	b.cmd("go-native", "go clean -cache", "go", "go clean -cache -modcache")
	b.cmd("composer-native", "composer clear-cache", "composer", "composer clear-cache")
	b.cmd("pip-native", "pip cache purge", "pip", "pip cache purge")
	b.cmdAt("uv-native", "uv cache clean", "uv", "uv cache clean", unit.TierPkgCache)
	// --prune=all discards every cached download rather than only those older
	// than the default 120 days. All of them are re-downloadable, which is the
	// whole distinction this tool draws.
	b.cmdAt("brew-native", "brew cleanup", "brew", "brew cleanup --prune=all", unit.TierPkgCache)

	b.paths("thumbnails", "thumbnails", unit.TierNative, true, "", ".cache/thumbnails")
	// The trash is what the user already chose to delete but kept the option
	// of taking back. Emptying it removes that option, so it is lossy and
	// opt-in -- it used to run by default as though it were a cache. File
	// managers recreate the directories on demand.
	b.paths("trash", "trash", unit.TierLossy, false, "--trash",
		".local/share/Trash/files", ".local/share/Trash/info",
		".local/share/Trash/expunged")

	// Tier 1: package-manager cache leftovers, re-downloaded on demand.
	//
	// Several are named twice, once per platform: macOS tools cache under
	// ~/Library/Caches rather than ~/.cache. One unit rather than two, because
	// only the location differs -- the tier and the reversibility are the same
	// claim about the same thing, and b.paths keeps only the paths that exist,
	// so the wrong one never registers.
	b.paths("npm-cacache", "npm _cacache", unit.TierPkgCache, true, "", ".npm/_cacache")
	b.paths("npm-npx", "npm _npx", unit.TierPkgCache, true, "", ".npm/_npx")
	b.paths("npm-logs", "npm _logs", unit.TierPkgCache, true, "", ".npm/_logs")
	b.paths("yarn-classic", "yarn (classic)", unit.TierPkgCache, true, "",
		".cache/yarn", "Library/Caches/Yarn")
	// metadata is the registry metadata berry caches per package; it refetches.
	// index is left alone: it maps the global cache and is small.
	b.paths("yarn-berry", "yarn berry cache", unit.TierPkgCache, true, "",
		".yarn/berry/cache", ".yarn/berry/metadata")
	// Downloaded core, plugin and theme zips. packages/ is left alone: those
	// are installed wp-cli commands, not downloads.
	b.paths("wp-cli-cache", "wp-cli cache", unit.TierPkgCache, true, "", ".wp-cli/cache")
	b.paths("pnpm-cache", "pnpm cache", unit.TierPkgCache, true, "",
		".cache/pnpm", "Library/Caches/pnpm")
	b.paths("pnpm-store", "pnpm store", unit.TierPkgCache, true, "", ".local/share/pnpm/store")
	b.paths("bun-cache", "bun cache", unit.TierPkgCache, true, "", ".bun/install/cache")
	b.paths("node-gyp", "node-gyp headers", unit.TierPkgCache, true, "",
		".cache/node-gyp", "Library/Caches/node-gyp")
	b.paths("go-build", "go build cache", unit.TierPkgCache, true, "",
		".cache/go-build", "Library/Caches/go-build")
	b.paths("go-modcache", "go module cache", unit.TierPkgCache, true, "", "go/pkg/mod")
	b.paths("composer-cache", "composer cache", unit.TierPkgCache, true, "",
		".cache/composer", "Library/Caches/composer")
	b.paths("uv-cache", "uv cache", unit.TierPkgCache, true, "",
		".cache/uv", "Library/Caches/uv")
	b.paths("pip-cache", "pip cache", unit.TierPkgCache, true, "",
		".cache/pip", "Library/Caches/pip")
	// Caches of standalone files: content-addressed, each file a miss when it
	// is absent and never half of an unpacked package. Under a free-space
	// target these give up their least recently used files first. Module
	// caches, registries and extracted archives are not among them.
	b.lru("go-build", "pip-cache", "npm-cacache", "thumbnails")
	b.paths("cargo-cache", "cargo registry", unit.TierPkgCache, true, "",
		".cargo/registry/cache", ".cargo/registry/src")
	b.paths("deno-cache", "deno cache", unit.TierPkgCache, true, "",
		".deno", "Library/Caches/deno")
	b.paths("nuget-cache", "nuget packages", unit.TierPkgCache, true, "", ".nuget/packages")
	b.paths("gem-cache", "gem cache", unit.TierPkgCache, true, "", ".gem")
	b.paths("gradle-daemon", "gradle daemon logs", unit.TierPkgCache, true, "", ".gradle/daemon")
	b.paths("phpactor", "phpactor index", unit.TierPkgCache, true, "", ".cache/phpactor")
	b.paths("devtools-mcp", "chrome-devtools-mcp", unit.TierPkgCache, true, "", ".cache/chrome-devtools-mcp")
	b.paths("act-cache", "act (gh actions)", unit.TierPkgCache, true, "", ".cache/act")
	b.paths("giget", "giget templates", unit.TierPkgCache, true, "", ".cache/giget")
	// Downloaded archives, not yet extracted. The extracted, installed
	// toolchains these feed are the costly part and sit a tier up, same split
	// as hf-prune above.
	b.paths("mise-cache", "mise download cache", unit.TierPkgCache, true, "",
		".cache/mise", "Library/Caches/mise")
	b.paths("asdf-downloads", "asdf download cache", unit.TierPkgCache, true, "", ".asdf/downloads")
	// rustup renames this into toolchains/ mid-install, so unlike every other
	// download cache here it is not safe to take while rustup is running. The
	// risk is unbounded (no lock rule can see an in-flight install), so this
	// stays at the free tier and nothing stronger reaches it by escalation.
	b.paths("rustup-downloads", "rustup download cache", unit.TierPkgCache, true, "", ".rustup/downloads")
	b.paths("volta-cache", "volta download cache", unit.TierPkgCache, true, "", ".volta/cache")
	b.paths("android-cache", "Android SDK cache", unit.TierPkgCache, true, "", ".android/cache")

	// Tool caches under ~/.cache that the tool rebuilds on its next run: linters,
	// formatters, bundlers and type checkers. Left out on purpose: poetry and
	// prisma (their cache holds downloaded engines and virtualenvs that cost a
	// re-download or break a project) and terraform (the plugin cache can be a
	// pinned, offline provider mirror).
	b.paths("devtool-caches", "linter, formatter and bundler caches", unit.TierPkgCache, true, "",
		".cache/eslint", ".cache/prettier", ".cache/typescript", ".cache/vite",
		".cache/webpack", ".cache/mypy", ".cache/ruff", ".cache/pre-commit",
		".cache/electron", ".cache/swift-package-manager")
	// Named one by one: ~/.expo also holds state (the login session), so the
	// parent directory is not a cache.
	b.paths("expo-caches", "Expo caches", unit.TierPkgCache, true, "",
		".expo/android-apk-cache", ".expo/ios-simulator-app-cache", ".expo/native-modules-cache",
		".expo/schema-cache", ".expo/template-cache", ".expo/versions-cache")
	// Cloud and cluster CLIs write logs and discovery caches they never read
	// back for anything but speed.
	b.paths("cli-logs", "cloud CLI logs and discovery caches", unit.TierPkgCache, true, "",
		".azure/logs", ".config/gcloud/logs", ".kube/cache")
	b.paths("version-manager-caches", "version manager download caches", unit.TierPkgCache, true, "",
		".pyenv/cache", ".rbenv/cache", ".hex/cache", ".opam/download-cache",
		".oh-my-zsh/cache", ".android/build-cache")

	// Local model storage, which is what changed most about what fills a disk
	// since the rest of this catalog was written. These reach tens to hundreds
	// of gigabytes.
	//
	// Reversible: every file re-downloads. Tier 3 because that download is
	// hours long and often metered, which is the whole distinction the ladder
	// exists to draw -- "comes back" and "comes back for free" are different
	// claims.
	//
	// Pruning is the exception and is deliberately separate. It discards only
	// revisions nothing references and downloads that never finished, so it is
	// cheap, needs no permission, and leaves working models alone. Same reason
	// the catalog prefers "npm cache clean" to deleting the directory: the tool
	// knows which parts are dead and we do not.
	b.cmdAt("hf-prune", "huggingface prune", "hf", "hf cache prune", unit.TierPkgCache)
	b.pathsAt("hf-cache", "huggingface models", unit.TierColdReload, true, "--models", b.hfCaches()...)
	if b.env.Has != nil && b.env.Has("ollama") {
		b.ollama()
	}
	b.pathsAt("torch-hub", "torch checkpoints", unit.TierColdReload, true, "--models",
		append(b.under(".cache/torch"), b.dir("TORCH_HOME"))...)
	b.paths("whisper-models", "whisper weights", unit.TierColdReload, true, "--models",
		".cache/whisper")
	b.paths("lmstudio-models", "LM Studio models", unit.TierColdReload, true, "--models",
		".lmstudio/models")
	// Chrome's on-device model lives in the profile, not the cache, and runs
	// to several gigabytes. Chrome fetches it again when a feature needs it.
	b.paths("chrome-ai-model", "Chrome on-device AI model", unit.TierColdReload, true, "--models",
		".config/google-chrome/OptGuideOnDeviceModel",
		".config/google-chrome/optimization_guide_model_store")

	// Compiled GPU shader binaries, one directory per game. A driver or Steam
	// update invalidates them anyway, and the game recompiles on next launch
	// with no re-download involved -- the same "regenerable, no data at risk"
	// claim as xcode-cache below, just cross-platform.
	b.paths("steam-shadercache", "Steam shader cache", unit.TierArtifact, true, "",
		".local/share/Steam/steamapps/shadercache",
		".steam/steam/steamapps/shadercache",
		".var/app/com.valvesoftware.Steam/.local/share/Steam/steamapps/shadercache",
		"Library/Application Support/Steam/steamapps/shadercache")
	b.steamCompatData()

	// macOS. Registered from this same table rather than a platform file: the
	// paths simply do not exist on Linux, so nothing registers there, and the
	// tier and reversibility decisions -- the part that matters -- are written
	// down once instead of once per platform.
	//
	// ~/Library/Caches is the ~/.cache analogue and the same "regenerable by
	// location" argument applies. ~/Library/Application Support is not: it
	// holds application state, and nothing here may claim it.
	b.paths("homebrew-cache", "homebrew downloads", unit.TierPkgCache, true, "",
		"Library/Caches/Homebrew")
	b.paths("cocoapods-cache", "cocoapods cache", unit.TierPkgCache, true, "",
		"Library/Caches/CocoaPods")
	b.paths("swiftpm-cache", "swift package cache", unit.TierPkgCache, true, "",
		"Library/Caches/org.swift.swiftpm")
	b.paths("xcode-cache", "Xcode cache", unit.TierArtifact, true, "",
		"Library/Caches/com.apple.dt.Xcode")
	b.paths("coresimulator-caches", "simulator caches", unit.TierArtifact, true, "",
		"Library/Developer/CoreSimulator/Caches")
	// Xcode regenerates the documentation index from the installed SDK.
	b.paths("xcode-doc-cache", "Xcode documentation cache", unit.TierArtifact, true, "",
		"Library/Developer/Xcode/DocumentationCache")

	// Logs and crash reports are written, never read back by the app that wrote
	// them. Application Support is otherwise off limits (see above); these are
	// the named exceptions: Chrome's updater keeps every extension package it
	// has downloaded, Google Drive keeps its own logs, and an interrupted
	// Docker Desktop install leaves a whole copy of the app behind.
	b.paths("macos-logs", "application logs and crash reports", unit.TierPkgCache, true, "",
		"Library/Logs")
	b.paths("chrome-updater-cache", "Chrome updater cache", unit.TierPkgCache, true, "",
		"Library/Application Support/Google/GoogleUpdater/crx_cache")
	b.paths("drivefs-logs", "Google Drive logs", unit.TierPkgCache, true, "",
		"Library/Application Support/Google/DriveFS/Logs")
	b.paths("docker-install-leftover", "unfinished Docker install", unit.TierPkgCache, true, "",
		"Library/Application Support/com.docker.install/in_progress")

	// Xcode's own state is opt-in for the reason JetBrains is: deleting it
	// under a running IDE breaks the session it is in the middle of, and lock
	// detection has no rule for Xcode yet.
	b.paths("xcode-derived-data", "Xcode derived data", unit.TierColdReload, true, "--xcode",
		"Library/Developer/Xcode/DerivedData")
	b.paths("ios-device-support", "iOS device support", unit.TierColdReload, true, "--xcode",
		"Library/Developer/Xcode/iOS DeviceSupport")

	// An archive is the built, signed artifact of a shipped release. Xcode
	// cannot recreate one from anything left on disk, which is exactly why
	// people keep them.
	b.paths("xcode-archives", "Xcode archives", unit.TierIrreplaceable, false, "--xcode",
		"Library/Developer/Xcode/Archives")

	// A simulator device holds installed apps and their data, not a cache.
	// Wiping it is closer to erasing a phone than to clearing a directory.
	b.paths("coresimulator-devices", "simulator devices", unit.TierLossy, false, "--simulators",
		"Library/Developer/CoreSimulator/Devices")

	// Tier 2: bigger regenerable artefacts.
	b.paths("playwright", "playwright browsers", unit.TierArtifact, true, "--playwright",
		".cache/ms-playwright", "Library/Caches/ms-playwright")

	// Tier 3: costs a reindex or a full cold re-download on next use.
	// Cross-language version managers: every pinned runtime re-downloads, and
	// on a polyglot machine this reaches multiple gigabytes, so each gets its
	// own flag rather than folding into gradle/maven's unflagged siblings.
	b.paths("mise-installs", "mise installed tools", unit.TierColdReload, true, "--mise",
		".local/share/mise/installs")
	b.paths("asdf-installs", "asdf installed tools", unit.TierColdReload, true, "--asdf",
		".asdf/installs")
	b.androidAVDs()
	b.jetbrainsOld()
	b.paths("jetbrains-cache", "JetBrains caches", unit.TierColdReload, true, "--jetbrains",
		".cache/JetBrains", "Library/Caches/JetBrains")
	b.paths("gradle-caches", "gradle caches", unit.TierColdReload, true, "--gradle", ".gradle/caches")
	b.paths("gradle-wrapper", "gradle wrapper", unit.TierColdReload, true, "--gradle", ".gradle/wrapper")
	b.paths("maven-repo", "maven repository", unit.TierColdReload, true, "--maven", ".m2/repository")
	b.paths("chrome-cache", "chrome cache", unit.TierColdReload, true, "--browsers",
		".cache/google-chrome", ".cache/Google", "Library/Caches/Google")
	b.paths("brave-cache", "brave cache", unit.TierColdReload, true, "--browsers",
		".cache/BraveSoftware", "Library/Caches/BraveSoftware", "Library/Caches/com.brave.Browser")
	b.paths("firefox-cache", "firefox cache", unit.TierColdReload, true, "--browsers", ".cache/mozilla")

	// Claude Code scratch state. Jobs and plugin versions are re-fetched or
	// regenerated; transcripts are not, so history is lossy and separate.
	b.paths("claude-jobs", "Claude job scratch", unit.TierArtifact, true, "--claude-jobs",
		".claude/jobs")
	// The installed version of a plugin runs from this cache, so only the
	// versions Claude Code itself has marked as left behind are taken.
	old, _ := filepath.Glob(filepath.Join(b.env.Home, ".claude/plugins/cache/*/*/*/.orphaned_at"))
	for i := range old {
		old[i] = filepath.Dir(old[i])
	}
	b.pathsAt("claude-plugins", "old Claude plugin versions", unit.TierArtifact, true,
		"--claude-plugins", old...)
	b.paths("claude-history", "Claude session transcripts", unit.TierLossy, false,
		"--claude-history", ".claude/projects")

	// Tier 5: may destroy the only copy. Never reached by escalation alone.
	// The Claude desktop app keeps its VM bundles under Application Support on
	// macOS, not under .config -- easily the largest single thing this ever
	// finds there, and silently missed entirely without this second path.
	b.paths("claude-vm", "Claude VM bundles", unit.TierIrreplaceable, false, "--claude-vm",
		".config/Claude/vm_bundles", "Library/Application Support/Claude/vm_bundles")

	// Flatpak. Each app pins the runtime version it was built against, so as
	// apps update the old runtimes are left behind unreferenced at 1-2GiB
	// apiece. Nothing removes them by default.
	//
	// The uninstall is opt-in: it changes what is installed rather than only
	// what is cached. The app caches are not. lock.Flatpak parks a running
	// app's cache, the way every other app's is parked.
	if env.Has != nil && env.Has("flatpak") {
		b.r.Add(&unit.Unit{ID: "flatpak-unused", Tier: unit.TierPkgCache, Reversible: true,
			Label: "unused flatpak runtimes", Kind: unit.KindCmd, Flag: "--flatpak",
			Command: "flatpak uninstall --unused -y", MountHint: "/var/lib/flatpak"})

		// ~/.var/app/<id>/cache is the sandbox's own ~/.cache. Its siblings are
		// not: "data" holds the application's real state and "config" its
		// settings, so the app directory is named a level at a time rather than
		// globbed.
		b.appCaches("flatpak-app-caches", "flatpak app caches", "",
			filepath.Join(b.env.Home, ".var", "app"))
	}

	// Docker is usually the single biggest reclaim on a developer machine, but
	// pruning volumes can drop database data, so it stays irreversible.
	if env.Has != nil && env.Has("docker") {
		b.docker()
	}
	if env.Has != nil && env.Has("podman") {
		b.podman()
	}

	// macOS Docker Desktop alternatives keep every container, image and
	// volume inside one VM disk image, directly under $HOME -- outside every
	// root --discover sweeps, so nothing else in this catalog ever sees them.
	// Same claim as docker-volumes: may hold a database nowhere else, so each
	// gets its own flag rather than folding into --docker.
	b.paths("orbstack-vm", "OrbStack VM disk", unit.TierIrreplaceable, false, "--orbstack",
		".orbstack/data", "Library/Group Containers/HUAQ24HBR6.dev.orbstack/data")
	// Newer colima runs its VM through Lima, under ~/.lima/colima: --lima
	// alone can therefore take it too. Both flags name a VM disk, so a person
	// passing either already means to drop a container runtime's storage.
	b.paths("colima-vm", "Colima VM disk", unit.TierIrreplaceable, false, "--colima", ".colima")
	b.paths("lima-vm", "Lima VM disks", unit.TierIrreplaceable, false, "--lima", ".lima")

	b.kiri()

	b.tmp()
	return b.r
}

// cmd registers a command unit when its tool is installed.
func (b *builder) cmd(id, label, bin, command string) {
	b.cmdAt(id, label, bin, command, unit.TierNative)
}

// cmdAt registers a native command at a tier other than free. Most of these
// cost nothing; a few cost a re-download of whatever they discard.
func (b *builder) cmdAt(id, label, bin, command string, tier unit.Tier) {
	if b.env.Has == nil || !b.env.Has(bin) {
		return
	}
	b.r.Add(&unit.Unit{ID: id, Tier: tier, Reversible: true, Label: label,
		Kind: unit.KindCmd, Command: command, MountHint: b.env.Home})
}

// appCaches registers one unit covering the "cache" directory of every app
// under root that has one.
//
// One unit rather than one per app: these are all the same kind of thing and a
// per-app breakdown would bury the rest of the report under however many
// flatpaks happen to be installed.
func (b *builder) appCaches(id, label, flag, root string) {
	apps, err := os.ReadDir(root)
	if err != nil {
		return
	}
	var present []string
	for _, a := range apps {
		if !a.IsDir() {
			continue
		}
		p := filepath.Join(root, a.Name(), "cache")
		if exists(p) {
			present = append(present, p)
		}
	}
	if len(present) == 0 {
		return
	}
	b.r.Add(&unit.Unit{ID: id, Tier: unit.TierPkgCache, Reversible: true, Label: label,
		Kind: unit.KindPaths, Paths: present, Flag: flag, MountHint: b.env.Home})
}

// paths registers a path unit, keeping only the paths that exist here.
func (b *builder) paths(id, label string, tier unit.Tier, reversible bool, flag string, rel ...string) {
	var abs []string
	for _, x := range rel {
		abs = append(abs, b.under(x)...)
	}
	b.pathsAt(id, label, tier, reversible, flag, abs...)
}

// under resolves a path relative to home. One under ~/.cache also resolves
// under $XDG_CACHE_HOME when that is set: tools that honour it write there,
// and those that do not still write to the default, so both are candidates.
func (b *builder) under(rel string) []string {
	out := []string{filepath.Join(b.env.Home, rel)}
	if rest, ok := strings.CutPrefix(rel, ".cache/"); ok {
		if xdg := b.dir("XDG_CACHE_HOME"); xdg != "" {
			out = append(out, filepath.Join(xdg, rest))
		}
	}
	return out
}

// dir reads a directory from the environment. Unset or relative reads as
// empty: the XDG spec calls a relative value invalid, and a relative path
// would be resolved against wherever reclaim happened to be run.
func (b *builder) dir(key string) string {
	if b.env.Getenv == nil {
		return ""
	}
	v := b.env.Getenv(key)
	if !filepath.IsAbs(v) {
		return ""
	}
	return filepath.Clean(v)
}

// pathsAt registers a unit over whichever of the absolute candidates exist.
// A candidate the runner would refuse -- an environment variable aimed at
// home or at / -- is dropped here, so it is never offered at all, and one
// inside another candidate is dropped as already covered.
func (b *builder) pathsAt(id, label string, tier unit.Tier, reversible bool, flag string, abs ...string) {
	var present []string
	for _, p := range abs {
		if p == "" || !exists(p) || runner.CheckSafe(p, b.env.Home) != nil {
			continue
		}
		present = append(present, filepath.Clean(p))
	}
	present = outermost(present)
	if len(present) == 0 {
		return
	}
	b.r.Add(&unit.Unit{ID: id, Tier: tier, Reversible: reversible, Label: label,
		Kind: unit.KindPaths, Paths: present, Flag: flag, MountHint: b.env.Home})
}

// lru marks registered units as trimmable file by file.
func (b *builder) lru(ids ...string) {
	for _, id := range ids {
		if u, ok := b.r.Get(id); ok {
			u.LRU = true
		}
	}
}

// hfCaches are the regenerable parts of every Hugging Face home. Never the
// home itself: it also holds the login -- "token" and "stored_tokens" -- and
// a token does not come back by downloading it again.
func (b *builder) hfCaches() []string {
	homes := append(b.under(".cache/huggingface"), b.dir("HF_HOME"))
	var out []string
	for _, h := range homes {
		if h == "" {
			continue
		}
		for _, sub := range []string{"hub", "xet", "datasets", "assets"} {
			out = append(out, filepath.Join(h, sub))
		}
	}
	for _, k := range []string{"HF_HUB_CACHE", "HUGGINGFACE_HUB_CACHE", "HF_XET_CACHE",
		"HF_DATASETS_CACHE", "HF_ASSETS_CACHE"} {
		out = append(out, b.dir(k))
	}
	return out
}

// outermost drops duplicates and any path inside another, keeping order.
func outermost(ps []string) []string {
	var out []string
	for i, p := range ps {
		covered := false
		for j, q := range ps {
			if p == q && j < i || p != q && strings.HasPrefix(p, q+string(filepath.Separator)) {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, p)
		}
	}
	return out
}

// jetbrainsVersion matches a per-version directory: "RustRover2025.3".
var jetbrainsVersion = regexp.MustCompile(`^([A-Za-z]+)(\d{4})\.(\d+)$`)

// jetbrainsOld registers the directories earlier IDE versions left behind.
// Every upgrade starts a new versioned directory and abandons the last one; a
// version is obsolete only when a newer one of the same product sits beside
// it. The newest of each product is the one in use and is never touched.
//
// Data (plugins and indexes in ~/.local/share) re-downloads or rebuilds, so it
// is reversible. Settings are not: an upgrade imports them once, if asked, and
// the old directory is the only copy of anything that was not.
// ~/.cache/JetBrains is not scanned: jetbrains-cache already owns it whole.
func (b *builder) jetbrainsOld() {
	data := oldVersions(filepath.Join(b.env.Home, ".local/share/JetBrains"))
	conf := oldVersions(filepath.Join(b.env.Home, ".config/JetBrains"))
	if len(data) > 0 {
		b.r.Add(&unit.Unit{ID: "jetbrains-old-data", Tier: unit.TierColdReload,
			Reversible: true, Label: "old JetBrains version data", Kind: unit.KindPaths,
			Paths: data, Flag: "--obsolete", MountHint: b.env.Home})
	}
	if len(conf) > 0 {
		b.r.Add(&unit.Unit{ID: "jetbrains-old-config", Tier: unit.TierLossy,
			Reversible: false, Label: "old JetBrains version settings", Kind: unit.KindPaths,
			Paths: conf, Flag: "--obsolete", MountHint: b.env.Home})
	}
}

// oldVersions lists every versioned directory in root that has a newer
// version of the same product beside it.
func oldVersions(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	type ver struct {
		dir         string
		year, minor int
	}
	byProduct := map[string][]ver{}
	for _, e := range entries {
		m := jetbrainsVersion.FindStringSubmatch(e.Name())
		if m == nil || !e.IsDir() {
			continue
		}
		y, _ := strconv.Atoi(m[2])
		n, _ := strconv.Atoi(m[3])
		p := strings.ToLower(m[1])
		byProduct[p] = append(byProduct[p], ver{filepath.Join(root, e.Name()), y, n})
	}
	var out []string
	for _, vs := range byProduct {
		sort.Slice(vs, func(i, j int) bool {
			if vs[i].year != vs[j].year {
				return vs[i].year > vs[j].year
			}
			return vs[i].minor > vs[j].minor
		})
		for _, v := range vs[1:] {
			out = append(out, v.dir)
		}
	}
	sort.Strings(out)
	return out
}
