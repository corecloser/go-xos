package xos

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// OpenRoot opens the named directory and returns a Root for it, as
// os.OpenRoot does, and the directory can be renamed or removed while the
// Root is open. Windows renames no directory that holds an open file,
// however the file and the directory were opened: a file open through the
// Root is one.
//
// os.OpenRoot opens the directory without FILE_SHARE_DELETE, and os has no
// way to make a Root of a handle. A Root opened through another is opened
// with the share mode, so the Root returned is one opened through the Root
// of the directory it is in, which is then closed. It parts from
// os.OpenRoot in three places:
//
//   - Its name. Root.Name is the directory's full path, where os.OpenRoot's
//     is name as it was given.
//   - What the Root of its directory does not open. A Root follows no link
//     that leaves it, so a directory named by a junction, or by a symbolic
//     link to another place than the directory the link is in, is opened by
//     os.OpenRoot and then again through that Root; so is a directory whose
//     own cannot be opened, and whatever is named under `\\?\` or `\??\`,
//     written with either separator: after those the system takes a name
//     as it is, and the directory it opens is not the one of the name's
//     full path. Its name is name and `.`, joined as a path, and for the
//     length of that second open it is held as os holds it. When that
//     second open fails, its error is returned, and nothing is held.
//   - A volume, which has no directory it is in: its root, and under those
//     prefixes the volume named alone (`\\?\C:`), which is no directory and
//     through which nothing is opened. Either is opened by os.OpenRoot,
//     named as it was given and held as os holds it. Nothing renames or
//     removes one.
//
//nolint:wrapcheck // os's own errors, as os.OpenRoot gives them
func OpenRoot(name string) (*os.Root, error) {
	if asWritten(name) {
		return again(name)
	}

	// The full path is the directory the system opens: it cleans the name as
	// FullPath does.
	full, err := syscall.FullPath(name)
	if err != nil {
		return os.OpenRoot(name)
	}

	dir, base, has := parent(full)
	if !has {
		return os.OpenRoot(name)
	}

	if root, err := within(dir, base); err == nil {
		return root, nil
	}

	// What its parent's Root does not open, and what nothing opens.
	return again(name)
}

// again opens name as os.OpenRoot does, and then again through that Root. What
// os.OpenRoot refuses is refused with its error, and what the second open
// refuses with that one's: the Root of the first is not what was asked for.
//
//nolint:wrapcheck // os's own errors
func again(name string) (*os.Root, error) {
	held, err := os.OpenRoot(name)
	if err != nil {
		return nil, err
	}

	root, err := held.OpenRoot(".")
	if err == nil {
		_ = held.Close()

		return root, nil
	}

	// A volume named alone is no directory: nothing is opened through it,
	// and nothing renames it. By its length: VolumeName writes the name's
	// slashes as it would itself.
	if asWritten(name) && len(filepath.VolumeName(name)) == len(name) {
		return held, nil
	}

	_ = held.Close()

	return nil, err
}

// asWritten reports whether name is under a prefix after which the system
// takes a name as it is, and cleans nothing of it: `\\?\`, and `\??\`, which
// FullPath takes for a directory. The full path of such a name is another
// directory, or none. A prefix that parts from one of these by a slash is
// held for it: what the system makes of that one, os.OpenRoot says.
func asWritten(name string) bool {
	const prefix = len(`\\?\`)

	if len(name) < prefix {
		return false
	}

	lead := strings.ReplaceAll(name[:prefix], "/", `\`)

	return lead == `\\?\` || lead == `\??\`
}

// within opens base through the Root of dir.
//
//nolint:wrapcheck // os's own errors
func within(dir, base string) (*os.Root, error) {
	held, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}

	defer func() { _ = held.Close() }()

	return held.OpenRoot(base)
}

// parent splits a full path into the directory it is in and its own name
// there. It is false for a path that has no such directory: a volume's root.
func parent(full string) (dir, base string, has bool) {
	volume := filepath.VolumeName(full)
	rest := strings.TrimRight(full[len(volume):], `\`)

	last := strings.LastIndexByte(rest, '\\')
	if last < 0 {
		return "", "", false
	}

	// The separator kept after a volume alone: `C:` is the current
	// directory of that drive, and `C:\` its root.
	return volume + rest[:max(last, 1)], rest[last+1:], true
}
