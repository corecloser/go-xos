//go:build windows

package xos

import (
	"os"
	"slices"
	"strings"
	"syscall"
)

// ReadDir reads the named directory and returns its entries sorted by name.
// Equivalent to os.ReadDir but with FILE_SHARE_DELETE on Windows.
func ReadDir(path string) ([]os.DirEntry, error) {
	file, err := Open(path)
	if err != nil {
		return nil, err
	}

	defer func() { _ = file.Close() }() // read-only: a close error carries nothing

	// os.ReadDir opens the path as a directory, so what is none is refused by
	// "open", as syscall.Open decides it: by the handle's information, whose
	// error is the answer for what has none to give, a device.
	var info syscall.ByHandleFileInformation

	err = syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info)
	if err != nil {
		return nil, &os.PathError{Op: opOpen, Path: path, Err: err}
	}

	if info.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return nil, &os.PathError{Op: opOpen, Path: path, Err: syscall.ENOTDIR}
	}

	entries, err := file.ReadDir(-1)

	slices.SortFunc(entries, func(a, b os.DirEntry) int {
		return strings.Compare(a.Name(), b.Name())
	})

	return entries, err //nolint:wrapcheck // Thin wrapper matching os.ReadDir signature.
}
