//go:build !windows

//nolint:wrapcheck // each call is os's own, its errors with it
package xos

import (
	"io/fs"
	"os"
)

// Open is os.Open.
func Open(name string) (*os.File, error) {
	return os.Open(name) // #nosec G304 -- the caller's path, as os.Open takes it
}

// Create is os.Create.
func Create(name string) (*os.File, error) {
	return os.Create(name) // #nosec G304 -- the caller's path, as os.Create takes it
}

// OpenFile is os.OpenFile.
func OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(name, flag, perm) // #nosec G304 -- the caller's path, as os.OpenFile takes it
}

// CreateTemp is os.CreateTemp.
func CreateTemp(dir, pattern string) (*os.File, error) {
	return os.CreateTemp(dir, pattern)
}

// ReadFile is os.ReadFile.
func ReadFile(name string) ([]byte, error) {
	return os.ReadFile(name) // #nosec G304 -- the caller's path, as os.ReadFile takes it
}

// WriteFile is os.WriteFile.
func WriteFile(name string, data []byte, perm os.FileMode) error {
	return os.WriteFile(name, data, perm) // #nosec G306 -- the caller's mode, as os.WriteFile takes it
}

// Truncate is os.Truncate.
func Truncate(name string, size int64) error {
	return os.Truncate(name, size)
}

// ReadDir is os.ReadDir.
func ReadDir(name string) ([]os.DirEntry, error) {
	return os.ReadDir(name)
}

// Rename is os.Rename.
func Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}

// OpenRoot is os.OpenRoot. On Windows the Root's Name is not always the name
// given: OpenRoot's documentation there (GOOS=windows go doc) says what it is.
func OpenRoot(name string) (*os.Root, error) {
	return os.OpenRoot(name)
}

// DirFS is os.DirFS.
func DirFS(dir string) fs.FS {
	return os.DirFS(dir)
}

// CopyFS is os.CopyFS.
func CopyFS(dir string, fsys fs.FS) error {
	return os.CopyFS(dir, fsys)
}
