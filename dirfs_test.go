package xos_test

// DirFS and CopyFS are os's, call for call, as the rest of the package is:
// each runs beside its os namesake on the same tree and the two agree on
// what the caller can see. Where they part is the file each holds open: one
// handed out by DirFS, and the one CopyFS is writing, can be renamed on
// Windows as on every other platform.

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go.farcloser.world/xos"
)

// seen is everything a caller can tell of an error, its text included.
func seen(err error, dir string) string {
	return identity(err, dir) + " | " + errorSeen(err, dir)
}

func describeInfo(info fs.FileInfo, err error, dir string) string {
	if err != nil {
		return seen(err, dir)
	}

	return info.Name() + " " + info.Mode().String() + " " + strconv.FormatInt(info.Size(), 10)
}

func describeEntries(entries []fs.DirEntry, err error, dir string) string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name()+" "+entry.Type().String())
	}

	return strings.Join(names, ", ") + " | " + seen(err, dir)
}

// dirFSCalls are the calls a file system made by DirFS answers, each as what
// a caller sees of its answer.
func dirFSCalls() map[string]func(fsys fs.FS, name, dir string) string {
	return map[string]func(fs.FS, string, string) string{
		"Open": func(fsys fs.FS, name, dir string) string {
			file, err := fsys.Open(name)
			if err != nil {
				return seen(err, dir)
			}

			defer func() { _ = file.Close() }()

			info, err := file.Stat()
			if err != nil || !info.IsDir() {
				data, readErr := io.ReadAll(file)

				return describeInfo(info, err, dir) + " holding " + string(data) + " | " + seen(readErr, dir)
			}

			listing, isDir := file.(fs.ReadDirFile)
			if !isDir {
				return "a directory that lists nothing"
			}

			entries, err := listing.ReadDir(-1)
			sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

			return describeInfo(info, nil, dir) + " listing " + describeEntries(entries, err, dir)
		},
		"ReadFile": func(fsys fs.FS, name, dir string) string {
			data, err := fs.ReadFile(fsys, name)

			return string(data) + " | " + seen(err, dir)
		},
		"ReadDir": func(fsys fs.FS, name, dir string) string {
			entries, err := fs.ReadDir(fsys, name)

			return describeEntries(entries, err, dir)
		},
		"Stat": func(fsys fs.FS, name, dir string) string {
			info, err := fs.Stat(fsys, name)

			return describeInfo(info, err, dir)
		},
		"Lstat": func(fsys fs.FS, name, dir string) string {
			info, err := fs.Lstat(fsys, name)

			return describeInfo(info, err, dir)
		},
		"ReadLink": func(fsys fs.FS, name, dir string) string {
			target, err := fs.ReadLink(fsys, name)

			return target + " | " + seen(err, dir)
		},
	}
}

func TestDirFSIsOsDirFS(t *testing.T) {
	t.Parallel()

	// The state itself, what is beside and under it, and names no fs.FS
	// takes.
	names := []string{
		"target", ".", "real", "absent", "target/below", "",
		"/target", "../target", "target/", "a//b", `back\slash`, "./target",
	}

	for _, start := range states(t) {
		ours, theirs := pair(t, start.setup)
		ourDir, theirDir := filepath.Dir(ours), filepath.Dir(theirs)

		for _, root := range []struct {
			name         string
			ours, theirs string
		}{
			{"plain", ourDir, theirDir},
			{"trailing separator", ourDir + string(os.PathSeparator), theirDir + string(os.PathSeparator)},
			{"missing", filepath.Join(ourDir, "none"), filepath.Join(theirDir, "none")},
		} {
			got, want := xos.DirFS(root.ours), os.DirFS(root.theirs)

			for _, name := range names {
				for call, describe := range dirFSCalls() {
					if g, w := describe(got, name, ourDir), describe(want, name, theirDir); g != w {
						t.Errorf(
							"%s(%q) in a %s root, on %s:\n xos %s\n os  %s",
							call,
							name,
							root.name,
							start.name,
							g,
							w,
						)
					}
				}
			}
		}
	}

	// "The directory dir must not be \"\"."
	for call, describe := range dirFSCalls() {
		if g, w := describe(xos.DirFS(""), "target", "DIR"), describe(os.DirFS(""), "target", "DIR"); g != w {
			t.Errorf("%s in a root of no name:\n xos %s\n os  %s", call, g, w)
		}
	}
}

// TestDirFSIsAFileSystem: what DirFS returns is held to what io/fs asks of
// a file system and of the four interfaces it is documented to implement.
func TestDirFSIsAFileSystem(t *testing.T) {
	t.Parallel()

	dir, made := t.TempDir(), time.Unix(1_700_000_000, 0)

	for name, data := range map[string]string{"top": "top", "sub/inner": "inner", "sub/deep/last": ""} {
		path := filepath.Join(dir, filepath.FromSlash(name))

		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Windows brings a directory's entry in its parent up to date only when
	// a handle on the directory closes: making a file in it does not, and
	// the entry would then tell another time than the directory itself.
	for _, sub := range []string{"sub/deep", "sub"} {
		if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(sub)), made, made); err != nil {
			t.Fatal(err)
		}
	}

	fsys := xos.DirFS(dir)

	if err := fstest.TestFS(fsys, "top", "sub/inner", "sub/deep/last"); err != nil {
		t.Error(err)
	}

	if _, is := fsys.(fs.StatFS); !is {
		t.Error("no fs.StatFS")
	}

	if _, is := fsys.(fs.ReadFileFS); !is {
		t.Error("no fs.ReadFileFS")
	}

	if _, is := fsys.(fs.ReadDirFS); !is {
		t.Error("no fs.ReadDirFS")
	}

	if _, is := fsys.(fs.ReadLinkFS); !is {
		t.Error("no fs.ReadLinkFS")
	}
}

// tree is what a directory holds, entry by entry: each one's kind and
// permission bits, and a file's content or a link's target.
func tree(t *testing.T, root string) string {
	t.Helper()

	var lines []string

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		line := filepath.ToSlash(rel) + " " + info.Mode().String()

		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			target, linkErr := os.Readlink(path)
			line += " -> " + target + " " + errorKind(linkErr)
		case info.Mode().IsRegular():
			data, readErr := os.ReadFile(path)
			line += " " + string(data) + " " + errorKind(readErr)
		}

		lines = append(lines, line)

		return nil
	})
	if err != nil {
		return "unwalked: " + errorKind(err)
	}

	return strings.Join(lines, "\n")
}

// source is a tree to copy: files plain, executable and read-only, a
// directory within a directory, one that is empty, and a link where the
// platform lets the test make one.
func source(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	for _, sub := range []string{"sub/deep", "empty"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(sub)), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for name, mode := range map[string]os.FileMode{
		"plain": 0o644, "runs": 0o755, "sub/inner": 0o600, "sub/deep/last": 0o644, "kept": 0o444,
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))

		if err := os.WriteFile(path, []byte("the content of "+name), mode); err != nil {
			t.Fatal(err)
		}

		// Windows cannot remove a read-only file.
		t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	}

	if canSymlink(t) {
		if err := os.Symlink("plain", filepath.Join(dir, "link")); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func TestCopyFSIsOsCopyFS(t *testing.T) {
	t.Parallel()

	files := os.DirFS(source(t))

	for name, test := range map[string]struct {
		fsys fs.FS
		// before puts what the destination holds before the copy.
		before func(t *testing.T, dir string)
		// at is the destination, under the directory before is given.
		at string
	}{
		"into a directory that is not there":        {fsys: files, at: "new/deeper"},
		"into a directory that is there":            {fsys: files, at: "."},
		"into a directory named with its separator": {fsys: files, at: "new/"},
		"onto a file of the same name": {fsys: files, at: ".", before: func(t *testing.T, dir string) {
			t.Helper()

			if err := os.WriteFile(filepath.Join(dir, "plain"), []byte("was there"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		"onto a directory of a file's name": {fsys: files, at: ".", before: func(t *testing.T, dir string) {
			t.Helper()

			if err := os.Mkdir(filepath.Join(dir, "plain"), 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		"into what is a file": {fsys: files, at: "file", before: func(t *testing.T, dir string) {
			t.Helper()

			if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		"a file that is no file, directory or link": {at: ".", fsys: fstest.MapFS{
			"first": {Data: []byte("first")},
			"pipe":  {Mode: fs.ModeNamedPipe | 0o644},
			"zlast": {Data: []byte("last")},
		}},
		"a file system of nothing": {at: "new", fsys: fstest.MapFS{}},
		"into a directory named up across a link": {fsys: files, at: "to/../out", before: func(t *testing.T, dir string) {
			t.Helper()

			if err := os.MkdirAll(filepath.Join(dir, "far", "deep"), 0o755); err != nil {
				t.Fatal(err)
			}

			if canSymlink(t) {
				if err := os.Symlink(filepath.Join("far", "deep"), filepath.Join(dir, "to")); err != nil {
					t.Fatal(err)
				}
			}
		}},
		"a file that cannot be read to its end": {at: ".", fsys: cut{fstest.MapFS{
			"first": {Data: []byte("first")},
			"short": {Data: []byte("short")},
			"zlast": {Data: []byte("last")},
		}}},
	} {
		ours, theirs := t.TempDir(), t.TempDir()

		if test.before != nil {
			test.before(t, ours)
			test.before(t, theirs)
		}

		// Joined by hand: filepath.Join would clean the destination, its
		// trailing separator and its ".." with it.
		gotErr := xos.CopyFS(ours+string(os.PathSeparator)+filepath.FromSlash(test.at), test.fsys)
		wantErr := os.CopyFS(theirs+string(os.PathSeparator)+filepath.FromSlash(test.at), test.fsys)

		if got, want := seen(gotErr, ours), seen(wantErr, theirs); got != want {
			t.Errorf("%s:\n xos %s\n os  %s", name, got, want)
		}

		if got, want := tree(t, ours), tree(t, theirs); got != want {
			t.Errorf("%s:\n xos left\n%s\n os left\n%s", name, got, want)
		}
	}
}

// cut is a file system whose file "short" fails when it is read.
type cut struct{ fstest.MapFS }

func (c cut) Open(name string) (fs.File, error) {
	file, err := c.MapFS.Open(name)
	if err != nil || name != "short" {
		return file, err
	}

	return cutFile{file}, nil
}

type cutFile struct{ fs.File }

func (cutFile) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// slow is a file system of one file, "held", whose content does not come
// until it is let through: what copies it holds the copy open meanwhile.
type slow struct {
	fstest.MapFS

	reading chan struct{}
	through chan struct{}
}

func newSlow() *slow {
	return &slow{
		MapFS:   fstest.MapFS{"held": {Data: []byte("held"), Mode: 0o644}},
		reading: make(chan struct{}, 1),
		through: make(chan struct{}),
	}
}

func (s *slow) Open(name string) (fs.File, error) {
	file, err := s.MapFS.Open(name)
	if err != nil || name != "held" {
		return file, err
	}

	return &slowFile{File: file, of: s}, nil
}

type slowFile struct {
	fs.File

	of *slow
}

func (f *slowFile) Read(p []byte) (int, error) {
	select {
	case f.of.reading <- struct{}{}:
	default:
	}

	<-f.of.through

	return f.File.Read(p)
}

// copying runs a copy of a slow file system into dir, and renames the file
// being written while it is held open, then lets the copy end. It reports
// the rename's outcome, the copy's, and what the directory then holds.
func copying(t *testing.T, copyFS func(string, fs.FS) error) string {
	t.Helper()

	dir, fsys := t.TempDir(), newSlow()
	done := make(chan error, 1)

	go func() { done <- copyFS(dir, fsys) }()

	select {
	case <-fsys.reading:
	case err := <-done:
		t.Fatalf("the copy ended before it read its file: %v", err)
	}

	renamed := os.Rename(filepath.Join(dir, "held"), filepath.Join(dir, "moved"))

	close(fsys.through)

	return "rename=" + errorKind(renamed) + "; copy=" + errorKind(<-done) + "; " +
		strings.ReplaceAll(tree(t, dir), "\n", ", ")
}

func TestCopyFSHoldsNoFileFromBeingRenamed(t *testing.T) {
	t.Parallel()

	got, want := copying(t, xos.CopyFS), copying(t, os.CopyFS)

	if runtime.GOOS != "windows" {
		if got != want {
			t.Errorf("xos %q, os %q", got, want)
		}

		if !strings.HasPrefix(got, "rename=none; copy=none; ") || !strings.Contains(got, "moved") {
			t.Errorf("the file a copy was writing was not renamed: %q", got)
		}

		return
	}

	// Windows: the xos column is the Unix column; the os column is os's
	// own, held apart here so that a change to either is seen.
	if !strings.HasPrefix(got, "rename=none; copy=none; ") || !strings.Contains(got, "moved") {
		t.Errorf("through xos on windows: %q, want the file renamed while it was written, as on Unix", got)
	}

	if strings.HasPrefix(want, "rename=none") {
		t.Errorf("through os on windows a file being written was renamed: %q", want)
	}
}
