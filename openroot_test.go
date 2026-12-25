package xos_test

// The contract, from OpenRoot's doc and os.OpenRoot's:
//   - what os.OpenRoot opens, OpenRoot opens, and what it refuses, OpenRoot
//     refuses with the same error, its identity and its text;
//   - the Root is on the directory os's is on: the same names in it, the
//     same files;
//   - the directory a Root is open on can be renamed, and removed with all
//     it holds, while the Root is open, and the Root goes on reading what it
//     was opened on. On Windows os.OpenRoot refuses both, held apart here so
//     a change to either is seen;
//   - that holds of a directory named by a link, whose own directory is
//     another: the directory the link leads to is the one that is free;
//   - the system's own rule is left as it is: Windows renames no directory
//     that holds an open file, and a file open through the Root is one;
//   - nothing else is held once OpenRoot has returned: the directory the
//     Root's is in can be removed, once it is empty, with the Root open;
//   - Name is name on every platform but Windows. There it is the
//     directory's full path; name and `.`, joined as a path, for a link out of
//     the directory it is in, for a name under `\??\` and for one under `\\?\`
//     that is not its full path; and name for a volume's root;
//   - a name under `\\?\` or `\??\` the system takes as it is: what it would
//     clean of another name is the name, and OpenRoot opens the directory
//     os.OpenRoot opens, or none.

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.farcloser.world/xos"
)

// rooted is a directory with what the names of rootNames lead to.
func rooted(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	for _, made := range []string{"plain", filepath.Join("in", "target"), filepath.Join("elsewhere", "far")} {
		if err := os.MkdirAll(filepath.Join(dir, made, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dir, made, "f"), []byte("in "+filepath.Base(made)), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("a file"), 0o644); err != nil {
		t.Fatal(err)
	}

	return dir
}

// rootNames are the names a Root is asked for under dir, by what they are,
// and those of them that the Root of their directory does not open: a link out
// of the directory the link is in, and on Windows a name under a prefix after
// which the system takes a name as it is. Those of own are opened by os alone,
// and their Root is its: a volume.
func rootNames(t *testing.T, dir string) (names map[string]string, out, own map[string]bool) {
	t.Helper()

	separator := string(os.PathSeparator)

	names = map[string]string{
		"a directory":               filepath.Join(dir, "plain"),
		"with a separator after it": filepath.Join(dir, "plain") + separator,
		"with two after it":         filepath.Join(dir, "plain") + separator + separator,
		"with slashes":              filepath.ToSlash(filepath.Join(dir, "plain")),
		"through its parent":        filepath.Join(dir, "in") + separator + ".." + separator + "plain",
		"with a dot after it":       filepath.Join(dir, "plain") + separator + ".",
		"a directory in another":    filepath.Join(dir, "in", "target"),
		"a missing name":            filepath.Join(dir, "missing"),
		"under a missing directory": filepath.Join(dir, "missing", "deeper"),
		"a file":                    filepath.Join(dir, "file"),
		"under a file":              filepath.Join(dir, "file", "under"),
		"no name":                   "",
		"a NUL in the name":         filepath.Join(dir, "pl") + "\x00ain",
		"the root of it all":        filepath.VolumeName(dir) + separator,
		"a directory of the root":   filepath.VolumeName(dir) + separator + first(dir),
	}

	out, own = map[string]bool{}, map[string]bool{"the root of it all": true}

	if runtime.GOOS == "windows" {
		asItIs(t, dir, names, out, own)
	}

	if !canSymlink(t) {
		return names, out, own
	}

	for link, target := range map[string]string{
		"a link beside":      "target",
		"a link to a place":  filepath.Join(dir, "elsewhere", "far"),
		"a link up and out":  filepath.Join("..", "elsewhere", "far"),
		"a link to nothing":  "missing",
		"a link to a file":   filepath.Join("..", "file"),
		"a link to its own":  ".",
		"a link to the root": filepath.VolumeName(dir) + separator,
	} {
		at := filepath.Join(dir, "in", strings.ReplaceAll(link, " ", "-"))

		if err := os.Symlink(target, at); err != nil {
			t.Fatal(err)
		}

		names[link] = at
	}

	names["a link to a place, with a separator after it"] = names["a link to a place"] + separator

	for _, link := range []string{
		"a link to a place", "a link to a place, with a separator after it", "a link up and out", "a link to the root",
	} {
		out[link] = true
	}

	return names, out, own
}

// asItIs adds the names Windows takes as they are, under a prefix that says
// so: it cleans none of them, and what would be cleaned of any other name is
// the name. A directory whose name ends in a dot is one only such a name
// reaches. The same by a share, when the machine has the one of its drive, by
// the tree's device, which the system cleans, and under the prefixes written
// with slashes. A volume under each, with a separator after it, which is its
// root, and without, which is no directory.
func asItIs(t *testing.T, dir string, names map[string]string, out, own map[string]bool) {
	t.Helper()

	const prefix = `\\?\`

	dotted := prefix + dir + `\dotted.`

	for made, holds := range map[string]string{filepath.Join(dir, "dotted"): "in dotted", dotted: "in dotted with a dot"} {
		if err := os.Mkdir(made, 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(made+`\f`, []byte(holds), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// The test's own removal names it as any other, and so does not reach it.
	t.Cleanup(func() { _ = os.RemoveAll(dotted) })

	volume := filepath.VolumeName(dir)
	share := `localhost\` + strings.TrimSuffix(volume, ":") + "$" + dir[len(volume):]

	if root, err := os.OpenRoot(`\\` + share); err != nil {
		t.Logf("the drive has no share, and the names by one are refused alike: %v", err)
	} else {
		_ = root.Close()
	}

	for what, name := range map[string]string{
		"as it is but for a slash, through its parent":     `\\?/` + dir + `\in\..\plain`,
		"as it is but for its slashes, through its parent": `//?/` + filepath.ToSlash(dir) + `/in/../plain`,
		"by the object root, with slashes":                 `/??/` + filepath.ToSlash(dir) + `/plain`,
		"as it is, the root of it all":                     prefix + volume + `\`,
		"as it is but for its slashes, the root of it all": `//?/` + volume + `/`,
		"by the object root, the root of it all":           `\??\` + volume + `\`,
	} {
		names[what], out[what] = name, true
	}

	for what, name := range map[string]string{
		"as it is, a volume":                     prefix + volume,
		"as it is but for its slashes, a volume": `//?/` + volume,
		"by the object root, a volume":           `\??\` + volume,
		"by its device, a volume":                `\\.\` + volume,
		"by its device, the root of it all":      `\\.\` + volume + `\`,
	} {
		names[what], own[what] = name, true
	}

	names["a prefix alone"], names["the object root alone"] = prefix, `\??\`

	for how, at := range map[string]string{
		"as it is":             prefix + dir,
		"by a share":           `\\` + share,
		"by a share, as it is": prefix + `UNC\` + share,
		"by its device":        `\\.\` + dir,
		"by the object root":   `\??\` + dir,
	} {
		written := how == "by the object root" || strings.HasSuffix(how, "as it is")

		names[how] = at + `\plain`
		names[how+", with a separator after it"] = at + `\plain\`
		out[how], out[how+", with a separator after it"] = written, written

		for what, name := range map[string]string{
			", through its parent":      at + `\in\..\plain`,
			", with a dot after it":     at + `\plain.`,
			", with a dot element":      at + `\.\plain`,
			", with a slash":            at + `\in/target`,
			", that ends in a dot":      at + `\dotted.`,
			", of a name without a dot": at + `\dotted`,
		} {
			names[how+what] = name
			out[how+what] = written
		}
	}
}

// inTree reports whether name is written with the path of dir, after its volume.
func inTree(name, dir string) bool {
	return strings.Contains(filepath.ToSlash(name), filepath.ToSlash(dir[len(filepath.VolumeName(dir)):]))
}

// first is the first element of a full path, after its volume.
func first(path string) string {
	rest := strings.TrimLeft(path[len(filepath.VolumeName(path)):], `\/`)
	element, _, _ := strings.Cut(filepath.ToSlash(rest), "/")

	return element
}

// opened is what a caller has of an OpenRoot: the error, by its identity and
// its text, or what the Root is on, by the names in it and what its f holds.
// The names of a directory that is not the test's are not read.
func opened(root *os.Root, err error, dir string, listed bool) string {
	if err != nil {
		return identity(err, dir) + " " + digits.ReplaceAllString(errorSeen(err, dir), "N")
	}

	info, statErr := root.Stat(".")
	if statErr != nil || !info.IsDir() {
		return "a Root on no directory: " + errorKind(statErr)
	}

	if !listed {
		return "a Root"
	}

	var names []string

	entries, listErr := fs.ReadDir(root.FS(), ".")
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	content, readErr := root.ReadFile("f")

	return "a Root on " + strings.Join(names, ",") + " " + errorKind(listErr) +
		", f holds " + string(content) + " " + errorKind(readErr)
}

// rootName is the Name of a Root that OpenRoot opened on name.
func rootName(t *testing.T, name string, out, own bool) string {
	t.Helper()

	switch {
	case runtime.GOOS != "windows" || own:
		return name
	case out && os.IsPathSeparator(name[len(name)-1]):
		return name + "."
	case out:
		return name + `\.`
	}

	// The full path, cleaned as the system cleans one.
	full, err := filepath.Abs(name)
	if err != nil {
		t.Fatal(err)
	}

	return full
}

func TestOpenRootIsOsOpenRoot(t *testing.T) {
	t.Parallel()

	dir := rooted(t)
	names, out, own := rootNames(t, dir)

	for what, name := range names {
		// Listed when the directory is the test's own.
		listed := inTree(name, dir) && what != "a link to the root"

		ours, ourErr := xos.OpenRoot(name)
		theirs, theirErr := os.OpenRoot(name)

		if got, want := opened(ours, ourErr, dir, listed), opened(theirs, theirErr, dir, listed); got != want {
			t.Errorf("%s: xos %q, os %q", what, got, want)
		}

		if theirs != nil {
			_ = theirs.Close()
		}

		if ours == nil {
			continue
		}

		if got, want := ours.Name(), rootName(t, name, out[what], own[what]); got != want {
			t.Errorf("%s: the Root's name is %q, want %q", what, got, want)
		}

		if err := ours.Close(); err != nil {
			t.Errorf("%s: closing the Root: %v", what, err)
		}
	}
}

// TestOpenRootRefusesWhatNothingOpensThrough: a volume by a name that is not
// a volume's alone is opened by os, on no directory, and nothing is opened
// through that Root. OpenRoot has no Root to give that keeps its word, and
// says so.
func TestOpenRootRefusesWhatNothingOpensThrough(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "windows" {
		t.Skip("a volume is opened as no directory on Windows alone")
	}

	name := `\\?\GLOBALROOT\GLOBAL??\` + filepath.VolumeName(t.TempDir())

	theirs, err := os.OpenRoot(name)
	if err != nil {
		t.Skipf("os opens no Root on %s: %v", name, err)
	}

	_ = theirs.Close()

	ours, err := xos.OpenRoot(name)
	if ours != nil {
		_ = ours.Close()
	}

	if failed, is := errors.AsType[*os.PathError](
		err,
	); ours != nil || !is || failed.Op != "openat" ||
		failed.Path != "." {
		t.Fatalf("OpenRoot(%q) = %v, %v, want no Root and the error of opening . through os's", name, ours, err)
	}
}

// TestOpenRootOfARelativeName: a name that is no full path is the directory
// os opens for it, from the current directory.
func TestOpenRootOfARelativeName(t *testing.T) {
	dir := rooted(t)
	t.Chdir(filepath.Join(dir, "in"))

	separator := string(os.PathSeparator)

	names := []string{
		"target", ".", "..", "." + separator + "target", ".." + separator + "plain", "missing",
		"target" + separator + ".." + separator + "target", "target" + separator,
	}

	if volume := filepath.VolumeName(dir); len(volume) == len("C:") {
		names = append(names, volume, volume+"target", volume+".", volume+".."+separator+"plain")
	}

	// Under the object root the system cleans nothing, and the full path of such
	// a name is cleaned of the prefix itself by the dots after it.
	if runtime.GOOS == "windows" {
		volume := filepath.VolumeName(dir)
		rest := dir[len(volume):]

		names = append(names, `\??\..`+rest+`\plain`, `\??\`+volume+`\..\..`+rest+`\plain`)
	}

	for _, name := range names {
		ours, ourErr := xos.OpenRoot(name)
		theirs, theirErr := os.OpenRoot(name)

		if got, want := opened(ours, ourErr, dir, true), opened(theirs, theirErr, dir, true); got != want {
			t.Errorf("%q: xos %q, os %q", name, got, want)
		}

		if theirs != nil {
			_ = theirs.Close()
		}

		if ours == nil {
			continue
		}

		if got, want := ours.Name(), rootName(t, name, strings.HasPrefix(name, `\??\`), false); got != want {
			t.Errorf("%q: the Root's name is %q, want %q", name, got, want)
		}

		_ = ours.Close()
	}
}

// rootLife is the life of a directory a Root is open on: renamed away, its
// name taken again, then removed with all it holds while a file of it is
// held through the Root, each step by its outcome.
func rootLife(t *testing.T, open func(string) (*os.Root, error), named func(dir string) (name, at string)) string {
	t.Helper()

	dir := t.TempDir()
	name, at := named(dir)

	root, err := open(name)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = root.Close() }()

	away := filepath.Join(dir, "away")

	reads := func() string {
		content, readErr := root.ReadFile("f")

		return string(content) + " " + errorKind(readErr)
	}

	// In order: each step is a call, made as the list is built.
	steps := []string{
		"rename away=" + errorKind(os.Rename(at, away)),
		"the Root reads " + reads(),
		"make again=" + errorKind(os.Mkdir(at, 0o755)),
		"the Root lists " + listing(root),
	}

	// Held from here on, and not before: Windows renames no directory that
	// holds an open file, however the file was opened.
	file, err := root.Open("f")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	steps = append(steps,
		"remove="+errorKind(os.RemoveAll(away)),
		"away is "+onDisk(away))

	held, readErr := io.ReadAll(file)

	steps = append(steps,
		"the file reads "+string(held)+" "+errorKind(readErr),
		"close="+errorKind(root.Close()))

	return strings.Join(steps, "; ")
}

// listing is the names a Root's directory holds.
func listing(root *os.Root) string {
	var names []string

	entries, err := fs.ReadDir(root.FS(), ".")
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return strings.Join(names, ",") + " " + errorKind(err)
}

// heldDirectory makes a directory to hold under dir, and names it.
func heldDirectory(t *testing.T, dir string) string {
	t.Helper()

	held := filepath.Join(dir, "held")

	if err := os.MkdirAll(filepath.Join(held, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(held, "f"), []byte("held"), 0o644); err != nil {
		t.Fatal(err)
	}

	return held
}

func TestAHeldRootsDirectoryLife(t *testing.T) {
	t.Parallel()

	shapes := map[string]func(dir string) (name, at string){
		"by its path": func(dir string) (string, string) {
			held := heldDirectory(t, dir)

			return held, held
		},
		"by a path the system cleans": func(dir string) (string, string) {
			held := heldDirectory(t, dir)

			return held + string(os.PathSeparator) + "sub" + string(os.PathSeparator) + "..", held
		},
	}

	if canSymlink(t) {
		for shape, target := range map[string]func(held string) string{
			"by a link beside it":  filepath.Base,
			"by a link to a place": func(held string) string { return held },
		} {
			shapes[shape] = func(dir string) (string, string) {
				held := heldDirectory(t, dir)
				link := filepath.Join(dir, "link")

				if err := os.Symlink(target(held), link); err != nil {
					t.Fatal(err)
				}

				return link, held
			}
		}
	}

	const unix = "rename away=none; the Root reads held none; make again=none; the Root lists f,sub none; " +
		"remove=none; away is nothing; the file reads held none; close=none"

	for shape, named := range shapes {
		got := rootLife(t, xos.OpenRoot, named)
		want := rootLife(t, os.OpenRoot, named)

		if got != unix {
			t.Errorf("%s, through xos: %q, want %q", shape, got, unix)
		}

		switch {
		case runtime.GOOS != "windows":
			if want != unix {
				t.Errorf("%s, through os: %q, want %q", shape, want, unix)
			}
		// Windows: the os column is os's own, held apart here so a change
		// to it is seen.
		case strings.HasPrefix(want, "rename away=none"):
			t.Errorf("%s, through os on windows, a Root's directory was renamed: %q", shape, want)
		}
	}
}

// TestOpenRootHoldsNothingElse: the directory the Root's is in is removed,
// once it is empty, with the Root open.
func TestOpenRootHoldsNothingElse(t *testing.T) {
	t.Parallel()

	shapes := map[string]bool{"by its path": false}
	if canSymlink(t) {
		shapes["by a link to a place"] = true
	}

	for shape, linked := range shapes {
		dir := t.TempDir()
		parent := filepath.Join(dir, "parent")
		held := filepath.Join(parent, "held")
		name := held

		if err := os.MkdirAll(held, 0o755); err != nil {
			t.Fatal(err)
		}

		if linked {
			name = filepath.Join(dir, "link")

			if err := os.Symlink(held, name); err != nil {
				t.Fatal(err)
			}
		}

		root, err := xos.OpenRoot(name)
		if err != nil {
			t.Fatal(err)
		}

		steps := "remove it=" + errorKind(os.Remove(held)) + "; remove its directory=" + errorKind(os.Remove(parent)) +
			"; its directory is " + onDisk(parent) + "; close=" + errorKind(root.Close())

		if want := "remove it=none; remove its directory=none; its directory is nothing; close=none"; steps != want {
			t.Errorf("%s: %q, want %q", shape, steps, want)
		}
	}
}

// TestADirectoryThatHoldsAnOpenFile: renamed everywhere but on Windows, which
// renames no directory that holds an open file, whatever opened the file and
// the directory. Held here so that a change to it is seen.
func TestADirectoryThatHoldsAnOpenFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	held := heldDirectory(t, dir)

	root, err := xos.OpenRoot(held)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = root.Close() }()

	file, err := root.Open("f")
	if err != nil {
		t.Fatal(err)
	}

	want := "none"
	if runtime.GOOS == "windows" {
		want = "permission"
	}

	if got := errorKind(os.Rename(held, filepath.Join(dir, "away"))); got != want {
		t.Errorf("renaming a directory a file of which is open: %s, want %s", got, want)
	}

	if err = file.Close(); err != nil {
		t.Fatal(err)
	}

	if got := errorKind(os.Rename(held, filepath.Join(dir, "away"))); got != "none" && want != "none" {
		t.Errorf("renaming it once the file is closed: %s, want none", got)
	}
}
