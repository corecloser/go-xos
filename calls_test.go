package xos_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.farcloser.world/xos"
)

// TestEveryCallOnce runs each call that holds a file for its own length once,
// so that no copy of Go's source ships without having run: a file written,
// read, truncated and listed, a tree copied, and what is no directory refused
// as os.ReadDir refuses it.
func TestEveryCallOnce(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "file")

	if err := xos.WriteFile(path, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := xos.Truncate(path, 4); err != nil {
		t.Fatal(err)
	}

	if data, err := xos.ReadFile(path); err != nil || string(data) != "cont" {
		t.Fatalf("ReadFile = %q, %v; want the four bytes Truncate left", data, err)
	}

	created, err := xos.Create(filepath.Join(dir, "other"))
	if err != nil {
		t.Fatal(err)
	}

	if err = created.Close(); err != nil {
		t.Fatal(err)
	}

	entries, err := xos.ReadDir(dir)
	if err != nil || len(entries) != 2 || entries[0].Name() != "file" || entries[1].Name() != "other" {
		t.Fatalf("ReadDir = %v, %v; want file and other", entries, err)
	}

	into := filepath.Join(t.TempDir(), "copy")
	if err = xos.CopyFS(into, xos.DirFS(dir)); err != nil {
		t.Fatal(err)
	}

	if data, readErr := os.ReadFile(filepath.Join(into, "file")); readErr != nil || string(data) != "cont" {
		t.Fatalf("the copy holds %q, %v; want the file's four bytes", data, readErr)
	}

	for _, name := range []string{path, os.DevNull} {
		_, got := xos.ReadDir(name)
		_, want := os.ReadDir(name)

		if got == nil || want == nil || got.Error() != want.Error() {
			t.Errorf("ReadDir(%s) = %v, want os.ReadDir's %v", name, got, want)
		}
	}
}
