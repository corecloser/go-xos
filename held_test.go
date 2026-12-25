package xos_test

// The one stated difference, as a whole life of a held file: opened through
// os and through xos, each of the calls that hold one, then renamed over,
// renamed away, removed, and read by the holder throughout. On every
// platform but Windows the two columns are the same; on Windows the os
// column is what os does there (the rename over and the removal refused
// while the handle is open) and the xos column is the Unix column, which
// is the package's reason to exist.

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.farcloser.world/xos"
)

// opens are the calls that hold a handle: the four that open a path, and a
// file system's Open.
func opens(xo bool) map[string]func(string) (*os.File, error) {
	if xo {
		return map[string]func(string) (*os.File, error){
			"Open":   xos.Open,
			"Create": func(p string) (*os.File, error) { return xos.OpenFile(p, os.O_RDWR, 0o644) },
			"OpenFile read": func(p string) (*os.File, error) {
				return xos.OpenFile(p, os.O_RDONLY, 0)
			},
			"OpenFile append": func(p string) (*os.File, error) {
				return xos.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0o644)
			},
			"DirFS Open": func(p string) (*os.File, error) { return within(xos.DirFS(filepath.Dir(p)), p) },
		}
	}

	return map[string]func(string) (*os.File, error){
		"Open":   os.Open,
		"Create": func(p string) (*os.File, error) { return os.OpenFile(p, os.O_RDWR, 0o644) },
		"OpenFile read": func(p string) (*os.File, error) {
			return os.OpenFile(p, os.O_RDONLY, 0)
		},
		"OpenFile append": func(p string) (*os.File, error) {
			return os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0o644)
		},
		"DirFS Open": func(p string) (*os.File, error) { return within(os.DirFS(filepath.Dir(p)), p) },
	}
}

// within opens a path through a file system of its directory.
func within(fsys fs.FS, path string) (*os.File, error) {
	opened, err := fsys.Open(filepath.Base(path))
	if err != nil {
		return nil, err
	}

	file, is := opened.(*os.File)
	if !is {
		_ = opened.Close()

		return nil, fmt.Errorf("the file system opened no *os.File: %w", fs.ErrInvalid)
	}

	return file, nil
}

// life runs the held file's life and reports each step's outcome; the
// holder reads what it opened only when it opened for reading.
func life(t *testing.T, open func(string) (*os.File, error), rename func(string, string) error, readable bool) string {
	t.Helper()

	dir := t.TempDir()
	held := filepath.Join(dir, "held")
	incoming := filepath.Join(dir, "incoming")

	for path, data := range map[string]string{held: "held", incoming: "incoming"} {
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	holder, err := open(held)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = holder.Close() }()

	var steps []string

	step := func(name string, err error) {
		steps = append(steps, name+"="+errorKind(err))
	}

	// Renamed over: the holder keeps the file it opened.
	step("rename over", rename(incoming, held))

	// What the path holds, its content alone: the mode is the platform's.
	_, content, _ := strings.Cut(onDisk(held), " ")
	steps = append(steps, "path holds "+content)
	// Renamed away, by os: what the holder's handle permits.
	step("rename away", os.Rename(held, filepath.Join(dir, "away")))
	// Removed, by os.
	step("remove", os.Remove(filepath.Join(dir, "away")))
	step("remove original", os.Remove(held))

	if readable {
		if _, seekErr := holder.Seek(0, io.SeekStart); seekErr != nil {
			t.Fatal(seekErr)
		}

		data, readErr := io.ReadAll(holder)
		if readErr != nil {
			t.Fatal(readErr)
		}

		steps = append(steps, "holder reads "+string(data))
	}

	return strings.Join(steps, "; ")
}

func TestHeldFileLife(t *testing.T) {
	t.Parallel()

	for name, open := range opens(true) {
		readable := name != "OpenFile append"
		got := life(t, open, xos.Rename, readable)
		want := life(t, opens(false)[name], os.Rename, readable)

		if runtime.GOOS != "windows" {
			if got != want {
				t.Errorf("%s: xos %q, os %q", name, got, want)
			}

			continue
		}

		// Windows: the xos column is the Unix column; the os column is
		// os's own, held apart here so a change to either is seen.
		unix := map[string]string{
			"Open":            "rename over=none; path holds incoming; rename away=none; remove=none; remove original=not exist; holder reads held",
			"OpenFile read":   "rename over=none; path holds incoming; rename away=none; remove=none; remove original=not exist; holder reads held",
			"Create":          "rename over=none; path holds incoming; rename away=none; remove=none; remove original=not exist; holder reads held",
			"OpenFile append": "rename over=none; path holds incoming; rename away=none; remove=none; remove original=not exist",
			"DirFS Open":      "rename over=none; path holds incoming; rename away=none; remove=none; remove original=not exist; holder reads held",
		}

		if got != unix[name] {
			t.Errorf("%s through xos on windows: %q, want Unix's %q", name, got, unix[name])
		}

		if strings.HasPrefix(want, "rename over=none") {
			t.Errorf("%s through os on windows replaced a held file: %q", name, want)
		}
	}
}

// TestARemovedHeldFilesNameIsFree: a file held through xos is removed by
// os.Remove, and its name is free at once: created again while the holder
// still reads what it opened, in a directory that is then removed with the
// file still held. On Windows os's own opens refuse the removal, held apart
// here so a change to either is seen.
func TestARemovedHeldFilesNameIsFree(t *testing.T) {
	t.Parallel()

	for _, through := range []bool{true, false} {
		for name, open := range opens(through) {
			dir := filepath.Join(t.TempDir(), "dir")
			path := filepath.Join(dir, "held")

			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(path, []byte("held"), 0o644); err != nil {
				t.Fatal(err)
			}

			holder, err := open(path)
			if err != nil {
				t.Fatal(err)
			}

			removed := os.Remove(path)

			if !through && runtime.GOOS == "windows" {
				if removed == nil {
					t.Errorf("%s through os on windows: a held file was removed", name)
				}

				_ = holder.Close()

				continue
			}

			// In order: each step is a call, made as the list is built.
			steps := []string{
				"remove=" + errorKind(removed),
				"create again=" + errorKind(os.WriteFile(path, []byte("again"), 0o644)),
				"path holds " + strings.SplitN(onDisk(path), " ", 2)[1],
			}

			if name != "OpenFile append" {
				data, readErr := io.ReadAll(holder)
				steps = append(steps, "holder reads "+string(data)+" "+errorKind(readErr))
			}

			steps = append(steps,
				"remove again="+errorKind(os.Remove(path)),
				"remove the directory="+errorKind(os.Remove(dir)))

			want := "remove=none; create again=none; path holds again; holder reads held none; " +
				"remove again=none; remove the directory=none"
			if name == "OpenFile append" {
				want = strings.Replace(want, "holder reads held none; ", "", 1)
			}

			if got := strings.Join(steps, "; "); got != want {
				t.Errorf("%s (xos %t): %q, want %q", name, through, got, want)
			}

			if err = holder.Close(); err != nil {
				t.Errorf("%s (xos %t): closing the holder: %v", name, through, err)
			}
		}
	}
}
