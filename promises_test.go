package xos_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"go.farcloser.world/xos"
)

// TestCreateTempWithNoDirectory: a file made with no directory named is in
// the directory for temporary files.
func TestCreateTempWithNoDirectory(t *testing.T) {
	t.Parallel()

	file, err := xos.CreateTemp("", "xos-*-none")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	})

	//nolint:usetesting // os.TempDir is the directory the promise names; t.TempDir is another.
	if got, want := filepath.Dir(file.Name()), filepath.Clean(os.TempDir()); got != want {
		t.Errorf("made in %q, want the directory for temporary files, %q", got, want)
	}
}

// TestAHeldTemporaryFilesLife: the file CreateTemp returns is held as Open
// holds one. While it is open another file is renamed over its name, it is
// renamed away, and it is removed, and what holds it still writes and reads
// it.
func TestAHeldTemporaryFilesLife(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	held, err := xos.CreateTemp(dir, "held-*")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = held.Close() })

	name := held.Name()
	incoming := filepath.Join(dir, "incoming")

	if err = os.WriteFile(incoming, []byte("incoming"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err = xos.Rename(incoming, name); err != nil {
		t.Fatalf("renaming over the held file: %v", err)
	}

	if content, readErr := os.ReadFile(name); readErr != nil || string(content) != "incoming" {
		t.Errorf("the name holds %q, %v; want the file renamed over it", content, readErr)
	}

	other, err := xos.CreateTemp(dir, "held-*")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = other.Close() })

	away := filepath.Join(dir, "away")

	if err = xos.Rename(other.Name(), away); err != nil {
		t.Fatalf("renaming the held file away: %v", err)
	}

	if err = os.Remove(away); err != nil {
		t.Fatalf("removing the held file: %v", err)
	}

	if _, err = os.Stat(away); !errorIs(err, fs.ErrNotExist) {
		t.Errorf("the removed file is still there: %v", err)
	}

	for _, file := range []*os.File{held, other} {
		if _, err = file.WriteAt([]byte("held"), 0); err != nil {
			t.Fatalf("writing the held file: %v", err)
		}

		read := make([]byte, len("held"))
		if _, err = file.ReadAt(read, 0); err != nil || string(read) != "held" {
			t.Errorf("the holder reads %q, %v; want what it wrote", read, err)
		}
	}
}

// TestDirFSFollowsALinkOutOfItsTree: DirFS is no boundary, as its
// documentation says: a symbolic link in the tree that points outside it is
// followed.
func TestDirFSFollowsALinkOutOfItsTree(t *testing.T) {
	t.Parallel()

	if !canSymlink(t) {
		t.Skip("no symbolic links here")
	}

	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}

	tree := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(tree, "link")); err != nil {
		t.Fatal(err)
	}

	for name, fsys := range map[string]fs.FS{"xos": xos.DirFS(tree), "os": os.DirFS(tree)} {
		content, err := fs.ReadFile(fsys, "link")
		if err != nil || string(content) != "outside" {
			t.Errorf("%s.DirFS read %q, %v through the link; want the file outside", name, content, err)
		}
	}
}
