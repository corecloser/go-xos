//go:build !windows

//nolint:wrapcheck // each call is os's own, its errors with it
package xos

import (
	"io/fs"
	"os"
)

// Open is [os.Open]. On Windows, the file it returns can be renamed or removed
// while it is open.
func Open(name string) (*os.File, error) {
	return os.Open(name) // #nosec G304 -- the caller's path, as os.Open takes it
}

// Create is [os.Create]. On Windows, the file it returns can be renamed or removed
// while it is open.
func Create(name string) (*os.File, error) {
	return os.Create(name) // #nosec G304 -- the caller's path, as os.Create takes it
}

// OpenFile is [os.OpenFile]. On Windows, the file it returns can be renamed or removed
// while it is open.
func OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(name, flag, perm) // #nosec G304 -- the caller's path, as os.OpenFile takes it
}

// CreateTemp is [os.CreateTemp]. On Windows, the file it returns can be renamed or removed
// while it is open.
func CreateTemp(dir, pattern string) (*os.File, error) {
	return os.CreateTemp(dir, pattern)
}

// ReadFile is [os.ReadFile]. On Windows, the file can be renamed or removed during
// the call.
func ReadFile(name string) ([]byte, error) {
	return os.ReadFile(name) // #nosec G304 -- the caller's path, as os.ReadFile takes it
}

// WriteFile is [os.WriteFile]. On Windows, the file can be renamed or removed during
// the call.
func WriteFile(name string, data []byte, perm os.FileMode) error {
	return os.WriteFile(name, data, perm) // #nosec G306 -- the caller's mode, as os.WriteFile takes it
}

// Truncate is [os.Truncate]. On Windows, the file can be renamed or removed during
// the call.
func Truncate(name string, size int64) error {
	return os.Truncate(name, size)
}

// ReadDir is [os.ReadDir]. On Windows, the directory can be renamed or removed during
// the call.
func ReadDir(name string) ([]os.DirEntry, error) {
	return os.ReadDir(name)
}

// Rename is [os.Rename]. On Windows, it also replaces a newpath that is open,
// where the volume allows it: its documentation there (GOOS=windows go doc)
// says when.
func Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}

// OpenRoot is [os.OpenRoot]. On Windows, the directory can be renamed or
// removed while the Root is open, and the Root's name is not always the name
// given: its documentation there (GOOS=windows go doc) says what it is.
func OpenRoot(name string) (*os.Root, error) {
	return os.OpenRoot(name)
}

// DirFS is [os.DirFS]. On Windows, a file opened through it can be renamed or
// removed while it is open.
func DirFS(dir string) fs.FS {
	return os.DirFS(dir)
}

// CopyFS is [os.CopyFS]. On Windows, a file it writes can be renamed or
// removed during the call.
func CopyFS(dir string, fsys fs.FS) error {
	return os.CopyFS(dir, fsys)
}
