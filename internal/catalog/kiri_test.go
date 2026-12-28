package catalog

import (
	"path/filepath"
	"testing"
)

func TestKiriOffersOnlyWhatComesBack(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "Library/Application Support/Kiri")
	mkdir(t, filepath.Join(root, "scanner/db"))
	mkdir(t, filepath.Join(root, "vm"))
	r := Build(Env{Home: home, Has: func(b string) bool { return b == "kiri" }})

	for _, id := range []string{"kiri-storage", "kiri-scanner-db"} {
		u, ok := r.Get(id)
		if !ok {
			t.Fatalf("%s not registered", id)
		}
		if u.Flag != "--kiri" || !u.Reversible {
			t.Errorf("%s: flag %q reversible %v", id, u.Flag, u.Reversible)
		}
	}
	// The VM disk holds every volume, and may be the only copy of a database.
	for _, u := range r.All() {
		for _, p := range append(u.Paths, u.SizePaths...) {
			if p == root || p == filepath.Join(root, "vm") {
				t.Errorf("%s reaches the VM disk: %s", u.ID, p)
			}
		}
	}
}
