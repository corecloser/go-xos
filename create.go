// Originally from go stdlib:
//
// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE-golang file.

package xos

import (
	"io"
	"os"
	"slices"
)

// ReadFile reads the named file and returns its contents.
// Equivalent to os.ReadFile but with FILE_SHARE_DELETE on Windows.
func ReadFile(path string) ([]byte, error) {
	file, err := Open(path)
	if err != nil {
		return nil, err
	}

	defer func() { _ = file.Close() }() // read-only: a close error carries nothing

	return readFileContents(file)
}

// readFileContents reads an entire file, pre-allocating based on the file's
// stat size to avoid unnecessary re-allocations. Matches the stdlib's
// os.ReadFile behavior.
func readFileContents(file *os.File) ([]byte, error) {
	var size int

	zeroSize := true

	if fi, statErr := file.Stat(); statErr == nil {
		if s := fi.Size(); int64(int(s)) == s {
			size = int(s)
			zeroSize = s == 0
		}
	}

	size++ // One extra byte so the final read returns 0 + io.EOF.

	if size < minReadBuf {
		size = minReadBuf
	}

	data := make([]byte, 0, size)

	for {
		n, err := file.Read(data[len(data):cap(data)])
		data = data[:len(data)+n]

		if err != nil {
			if err == io.EOF {
				err = nil
			}

			return data, err
		}

		capRemain := cap(data) - len(data)
		if capRemain == 0 || (zeroSize && capRemain < minReadBuf) {
			data = slices.Grow(data, minReadBuf)
		}
	}
}

// Create creates or truncates the named file. If the file already exists,
// it is truncated. If the file does not exist, it is created with mode 0o666
// (before umask). The associated file descriptor has mode O_RDWR.
// Equivalent to os.Create but with FILE_SHARE_DELETE on Windows.
func Create(path string) (*os.File, error) {
	return OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, defaultPerm)
}

// WriteFile writes data to the named file, creating it if necessary.
// If the file does not exist, WriteFile creates it with permissions perm (before umask);
// otherwise WriteFile truncates it before writing, without changing permissions.
// Equivalent to os.WriteFile but with FILE_SHARE_DELETE on Windows.
func WriteFile(path string, data []byte, perm os.FileMode) error {
	file, err := OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}

	_, err = file.Write(data)

	if closeErr := file.Close(); closeErr != nil && err == nil {
		err = closeErr
	}

	return err
}
