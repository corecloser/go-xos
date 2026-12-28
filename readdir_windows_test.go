//go:build windows

package xos_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"testing"

	"go.farcloser.world/xos"
)

// TestReadDirOfADevice holds ReadDir to os.ReadDir for the null device, which
// opens and is no directory, and has no file information to say so with: the
// error is the one of asking for it, and is not that nothing is there.
func TestReadDirOfADevice(t *testing.T) {
	t.Parallel()

	for _, name := range []string{os.DevNull, `\\.\NUL`} {
		_, got := xos.ReadDir(name)
		_, want := os.ReadDir(name)

		if got == nil || fmt.Sprint(got) != fmt.Sprint(want) ||
			errors.Is(got, fs.ErrNotExist) != errors.Is(want, fs.ErrNotExist) {
			t.Errorf("ReadDir(%s) = %v, want os.ReadDir's %v", name, got, want)
		}

		if _, isPath := errors.AsType[*fs.PathError](got); !isPath {
			t.Errorf("ReadDir(%s) = %T, want a *fs.PathError", name, got)
		}
	}
}
