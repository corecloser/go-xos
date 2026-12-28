//go:build !windows

package xos

import "os"

// OpenRoot opens the named directory and returns a Root for it, as
// os.OpenRoot does. On Windows the directory can be renamed or removed while
// the Root is open. On Unix this is the default behavior. On Windows the
// Root's Name is not always the name given: OpenRoot's documentation there
// (GOOS=windows go doc) says what it is.
//
//nolint:wrapcheck // Thin wrapper
func OpenRoot(name string) (*os.Root, error) {
	return os.OpenRoot(name)
}
