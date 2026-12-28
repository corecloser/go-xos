//go:build !windows

package xos

import "os"

// Rename renames (moves) oldpath to newpath, as os.Rename does: an oldpath
// that is no directory replaces a newpath that is none, open or not.
//
//nolint:wrapcheck // Thin wrapper
func Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
