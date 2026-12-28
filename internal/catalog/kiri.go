package catalog

import (
	"path/filepath"
	"strings"

	"github.com/mralaminahamed/reclaim/internal/unit"
)

// kiri covers what Kiri, a Docker Desktop alternative for macOS, can give back
// without losing anything. Its VM disk is never offered: every container,
// image and volume lives there, and docker's own units reach those by name.
func (b *builder) kiri() {
	if b.env.Has == nil || !b.env.Has("kiri") {
		return
	}
	// The VM disk does not shrink by itself after images are removed.
	b.r.Add(&unit.Unit{ID: "kiri-storage", Tier: unit.TierNative, Reversible: true,
		Label: "Kiri unused VM space", Kind: unit.KindCmd, Flag: "--kiri",
		Command: "kiri storage reclaim", MountHint: b.env.Home})

	// Grype's database, fetched again by the next "kiri scan". Kiri runs all
	// day, so a path unit would always be locked; grype deletes it itself.
	scanner := filepath.Join(b.env.Home, "Library/Application Support/Kiri/scanner")
	db := filepath.Join(scanner, "db")
	if !exists(db) || strings.Contains(scanner, "'") {
		return
	}
	b.r.Add(&unit.Unit{ID: "kiri-scanner-db", Tier: unit.TierColdReload, Reversible: true,
		Label: "Kiri vulnerability database", Kind: unit.KindCmd, Flag: "--kiri",
		Command:   "GRYPE_DB_CACHE_DIR='" + db + "' '" + scanner + "/grype' db delete",
		SizePaths: []string{db}, MountHint: b.env.Home})
}
