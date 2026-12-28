//go:build windows

package xos_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"go.farcloser.world/xos"
)

// TestRenameTakesAPrefixedNewpathAsWritten holds Rename to os.Rename for a
// newpath under `\\?\`, where the system cleans nothing of a name: a `..`
// after a directory that is not there, a name that ends with a dot or a space,
// a `.` in the path; and for one under `\??\`, and under the prefix written
// with the other slash. Each is renamed by both, in a directory of its own, and
// the error and what the directory then holds are the same.
func TestRenameTakesAPrefixedNewpathAsWritten(t *testing.T) {
	t.Parallel()

	under := func(prefix, suffix string) func(string) string {
		return func(dir string) string { return prefix + dir + suffix }
	}

	for name, newpath := range map[string]func(dir string) string{
		`\\?\ \absent\..\new`:   under(`\\?\`, `\absent\..\new`),
		`\\?\ \new.`:            under(`\\?\`, `\new.`),
		`\\?\ \new and a space`: under(`\\?\`, `\new `),
		`\\?\ \.\new`:           under(`\\?\`, `\.\new`),
		`\\?\ \new\`:            under(`\\?\`, `\new\`),
		`\\?\ \new`:             under(`\\?\`, `\new`),
		`\??\ \new`:             under(`\??\`, `\new`),
		`\??\ \absent\..\new`:   under(`\??\`, `\absent\..\new`),
		`//?/ /absent/../new`:   func(dir string) string { return `//?/` + filepath.ToSlash(dir) + `/absent/../new` },
		`//?/ /new`:             func(dir string) string { return `//?/` + filepath.ToSlash(dir) + `/new` },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			outcomes := [2]string{}

			for side, rename := range []func(string, string) error{xos.Rename, os.Rename} {
				dir := t.TempDir()
				old := filepath.Join(dir, "old")

				if err := os.WriteFile(old, []byte("old"), 0o600); err != nil {
					t.Fatal(err)
				}

				err := rename(old, newpath(dir))

				entries, listErr := os.ReadDir(dir)
				if listErr != nil {
					t.Fatal(listErr)
				}

				names := make([]string, 0, len(entries))
				for _, entry := range entries {
					names = append(names, fmt.Sprintf("%q", entry.Name()))
				}

				var errno syscall.Errno

				_ = errors.As(err, &errno)

				outcomes[side] = fmt.Sprintf("%T, errno %d, leaving %s", err, uintptr(errno), strings.Join(names, " "))
			}

			if outcomes[0] != outcomes[1] {
				t.Errorf("Rename: %s; os.Rename: %s", outcomes[0], outcomes[1])
			}
		})
	}
}
