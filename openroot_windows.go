package xos

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// OpenRoot opens the named directory and returns an [os.Root] for it, as
// [os.OpenRoot] does. The directory can be renamed or removed while the Root
// is open, which os.OpenRoot does not allow on Windows.
//
// One rule of Windows stays: it renames no directory that contains an open
// file, however the file and the directory were opened. A file open through
// the Root is such a file.
//
// os.OpenRoot opens the directory without FILE_SHARE_DELETE, and os has no
// way to make a Root from a handle. A Root opened through another Root is
// opened with the share mode. So OpenRoot opens the directory that contains
// name, opens name through that Root, and closes it: the Root returned is
// all that stays open. This parts from os.OpenRoot in three places:
//
//   - The Root's name. [os.Root.Name] returns the directory's full path,
//     where os.OpenRoot's returns name as it was given.
//   - A directory that cannot be opened through the one that contains it:
//     a junction, or a symbolic link that leads out of the directory the
//     link is in, since a Root follows no link that leaves it; a directory
//     whose containing directory cannot be opened; and any name under
//     `\\?\` or `\??\`, written with either separator, since Windows takes
//     such a name as it is written, and the directory it opens is not the
//     one of the name's full path. OpenRoot opens such a directory with
//     os.OpenRoot, opens `.` through that Root, closes the first and
//     returns the second. Root.Name then returns name with `.` as its last
//     element: `\\?\C:\dir\.` for `\\?\C:\dir`. While the second open runs,
//     the directory is held as os holds it. When the second open fails, its
//     error is returned and nothing stays open.
//   - A volume, which no directory contains: its root, and under those
//     prefixes the volume named alone (`\\?\C:`), which is no directory and
//     through which nothing is opened. Either is opened by os.OpenRoot
//     alone: the Root is named as name was given, and holds the volume as os
//     holds it. Nothing renames or removes a volume.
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

// again opens name with os.OpenRoot, then opens `.` through that Root and
// returns the second Root: the first holds the directory without the share
// mode, and is closed. An error of either open is returned as it is.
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

// asWritten reports whether name starts with a prefix after which Windows
// takes a name as it is written and cleans nothing of it: `\\?\`, or `\??\`,
// which FullPath takes for the name of a directory. The full path of such a
// name is another directory, or none, and is never used. A prefix written
// with a forward slash in place of a backslash counts as one of these:
// whether Windows opens anything by it is os.OpenRoot's answer.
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
