package xos_test

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"go.farcloser.world/xos"
)

// TestOpenFileIgnoresTheDirectoryBit: 0x4000 in the flag, the bit os.ReadDir
// opens with, makes os.OpenFile refuse what is no directory, and OpenFile
// opens it.
func TestOpenFileIgnoresTheDirectoryBit(t *testing.T) {
	t.Parallel()

	const directory = 0x4000

	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	file, err := xos.OpenFile(path, os.O_RDONLY|directory, 0)
	if err != nil {
		t.Fatalf("xos.OpenFile of a file with the bit: %v, want it opened", err)
	}

	_ = file.Close()

	theirs, err := os.OpenFile(path, os.O_RDONLY|directory, 0)
	if err == nil {
		_ = theirs.Close()
	}

	if !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("os.OpenFile of a file with the bit: %v, want ENOTDIR", err)
	}
}
