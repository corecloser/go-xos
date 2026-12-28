package xos_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.farcloser.world/xos"
)

// TestRenameIsOsRename: Rename, which on Windows is the package's own, beside
// os.Rename from and to every state a path can be in, nothing held: the same
// error, and the same two paths after.
func TestRenameIsOsRename(t *testing.T) {
	t.Parallel()

	for _, from := range states(t) {
		for _, to := range states(t) {
			ours, theirs := t.TempDir(), t.TempDir()

			for _, dir := range []string{ours, theirs} {
				from.setup(t, filepath.Join(dir, "old"))
				to.setup(t, filepath.Join(dir, "new"))
			}

			got := errorSeen(xos.Rename(filepath.Join(ours, "old"), filepath.Join(ours, "new")), ours)
			want := errorSeen(os.Rename(filepath.Join(theirs, "old"), filepath.Join(theirs, "new")), theirs)

			if got != want {
				t.Fatalf("from %s to %s: xos %q, os %q", from.name, to.name, got, want)
			}

			for _, name := range []string{"old", "new"} {
				if got, want := onDisk(filepath.Join(ours, name)), onDisk(filepath.Join(theirs, name)); got != want {
					t.Fatalf("from %s to %s: xos left %s %q, os %q", from.name, to.name, name, got, want)
				}
			}
		}
	}
}
