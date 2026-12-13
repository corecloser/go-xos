//go:build windows

// OpenFile is adapted from Go's syscall.Open (src/syscall/syscall_windows.go):
//
// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE-golang file.

// Windows file operations with FILE_SHARE_DELETE.
//
// Go's os.Open/os.OpenFile open handles with FILE_SHARE_READ|FILE_SHARE_WRITE
// but not FILE_SHARE_DELETE, which refuses os.Rename and os.Remove while any
// handle is open. OpenFile here is syscall.Open's Windows mapping with the
// share mode widened, kept in its shape so the two read side by side.

package xos

import (
	"errors"
	"io/fs"
	"os"
	"reflect"
	"syscall"
	"unsafe"
)

// procCreateFileW is the raw CreateFileW procedure handle.
// Used instead of syscall.CreateFile so we can capture GetLastError even for
// successful calls (needed to detect ERROR_ALREADY_EXISTS from OPEN_ALWAYS).
//
//nolint:gochecknoglobals // a lazily bound system procedure
var procCreateFileW = kernel32.NewProc("CreateFileW")

const (
	shareMode = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE | syscall.FILE_SHARE_DELETE

	// opOpen is the PathError.Op for file open operations.
	opOpen = "open"

	// ownerWrite is the Unix owner-write permission bit, used to map to FILE_ATTRIBUTE_READONLY.
	ownerWrite os.FileMode = 0o200
)

// The high 12 bits of an open flag carry FILE_FLAG_* attributes for CreateFile,
// as syscall.Open takes them; a bit there that is no
// such flag is ErrInvalid.
const (
	fileFlagsMask      = 0xFFF00000
	validFileFlagsMask = syscall.FILE_FLAG_OPEN_REPARSE_POINT |
		syscall.FILE_FLAG_BACKUP_SEMANTICS |
		syscall.FILE_FLAG_OVERLAPPED |
		fileFlagOpenNoRecall |
		fileFlagSessionAware |
		fileFlagPOSIXSemantics |
		fileFlagDeleteOnClose |
		fileFlagSequentialScan |
		fileFlagNoBuffering |
		fileFlagRandomAccess |
		fileFlagWriteThrough
)

// appendAccess combines the file access rights Go sets for O_APPEND on Windows:
// FILE_APPEND_DATA (0x0004) + FILE_WRITE_ATTRIBUTES (0x0100) +
// FILE_WRITE_EA (0x0010) + STANDARD_RIGHTS_WRITE (0x0002_0000) +
// SYNCHRONIZE (0x0010_0000).
const appendAccess = 0x00120114

// Open opens a file for reading. The handle includes FILE_SHARE_DELETE so
// that concurrent rename or deletion by other handles is permitted.
func Open(path string) (*os.File, error) {
	return OpenFile(path, os.O_RDONLY, 0)
}

// OpenFile opens a file with the given flags and permissions. The handle
// includes FILE_SHARE_DELETE so that concurrent rename or deletion by
// other handles is permitted.
//
//nolint:gocognit // mirrors the standard library's Windows open, whose shape it keeps for comparison
func OpenFile(path string, flag int, perm os.FileMode) (*os.File, error) {
	if path == "" {
		return nil, &os.PathError{Op: opOpen, Path: path, Err: syscall.ERROR_FILE_NOT_FOUND}
	}

	pathp, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: opOpen, Path: path, Err: err}
	}

	if fileFlags(flag)&^validFileFlagsMask != 0 {
		return nil, &os.PathError{Op: opOpen, Path: path, Err: fs.ErrInvalid}
	}

	access := accessMode(flag)
	createmode := creationDisposition(flag)
	attrs := fileAttributes(flag, perm)

	handle, alreadyExists, err := createFileShareDelete(pathp, access, createmode, attrs)
	if err != nil {
		// Map ERROR_ACCESS_DENIED to EISDIR when the target is a directory
		// opened without FILE_FLAG_BACKUP_SEMANTICS (i.e., for writing).
		if errors.Is(err, syscall.ERROR_ACCESS_DENIED) &&
			attrs&syscall.FILE_FLAG_BACKUP_SEMANTICS == 0 {
			fa, faErr := syscall.GetFileAttributes(pathp)
			if faErr == nil && fa&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 {
				err = syscall.EISDIR
			}
		}

		return nil, &os.PathError{Op: opOpen, Path: path, Err: err}
	}

	// Truncate after open on the raw handle, matching Go's O_TRUNC handling.
	// Only truncate when the file already existed — newly created files are
	// already empty. This matches the stdlib's condition check using
	// ERROR_ALREADY_EXISTS from OPEN_ALWAYS.
	if flag&os.O_TRUNC != 0 &&
		(createmode == syscall.OPEN_EXISTING || (createmode == syscall.OPEN_ALWAYS && alreadyExists)) {
		if truncErr := setEndOfFile(handle); truncErr != nil {
			// Silently ignore truncation failure on pipes and character devices,
			// matching Go's internal syscall.Open behavior.
			if errors.Is(truncErr, errInvalidParameter) {
				ft, ftErr := syscall.GetFileType(handle)
				if ftErr == nil && (ft == syscall.FILE_TYPE_PIPE || ft == syscall.FILE_TYPE_CHAR) {
					truncErr = nil
				}
			}

			if truncErr != nil {
				_ = syscall.CloseHandle(handle) // best-effort cleanup on the failure path

				return nil, &os.PathError{Op: opOpen, Path: path, Err: truncErr}
			}
		}
	}

	file := os.NewFile(uintptr(handle), path)

	if flag&os.O_APPEND != 0 {
		if err := markAppend(file); err != nil {
			_ = file.Close()

			return nil, &os.PathError{Op: opOpen, Path: path, Err: err}
		}
	}

	return file, nil
}

var errAppendMark = errors.New("xos: os.File has no appendMode field to set")

// markAppend sets the mark os.OpenFile sets on a file opened with O_APPEND
// and os.NewFile cannot: WriteAt then refuses, as it does on a file os
// opened. The field is os's own, found by name; a Go release that moves it
// fails here and in the parity test before it reaches a consumer.
func markAppend(file *os.File) error {
	outer := reflect.ValueOf(file).Elem()
	if outer.NumField() != 1 || outer.Field(0).Kind() != reflect.Pointer || outer.Field(0).IsNil() {
		return errAppendMark
	}

	field := outer.Field(0).Elem().FieldByName("appendMode")
	if !field.IsValid() || field.Kind() != reflect.Bool {
		return errAppendMark
	}

	// #nosec G103 -- the field's own address, written as the bool it is
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().SetBool(true)

	return nil
}

// Truncate changes the size of the named file.
// The handle includes FILE_SHARE_DELETE so that concurrent rename or
// deletion by other handles is permitted.
//
//nolint:wrapcheck // Thin wrapper matching os.Truncate signature.
func Truncate(path string, size int64) error {
	file, err := OpenFile(path, os.O_WRONLY, defaultPerm)
	if err != nil {
		return err
	}

	defer func() { _ = file.Close() }() // as os.Truncate: the truncate's error is the result

	return file.Truncate(size)
}

// createFileShareDelete calls CreateFileW with FILE_SHARE_DELETE via raw syscall,
// capturing GetLastError even for successful calls. This lets us detect
// ERROR_ALREADY_EXISTS from OPEN_ALWAYS (the syscall.CreateFile wrapper
// discards the error for valid handles).
func createFileShareDelete(
	name *uint16, access, createmode, attrs uint32,
) (handle syscall.Handle, alreadyExists bool, err error) {
	rawHandle, _, lastErr := syscall.SyscallN(
		procCreateFileW.Addr(),
		uintptr(unsafe.Pointer(name)), // #nosec G103 -- required for the CreateFileW syscall
		uintptr(access),
		uintptr(shareMode),
		0, // security attributes (nil = non-inheritable, matching Go's O_CLOEXEC default)
		uintptr(createmode),
		uintptr(attrs),
		0, // template file
	)

	handle = syscall.Handle(rawHandle)

	if handle == syscall.InvalidHandle {
		// The Errno stays the PathError.Err OpenFile makes of it, as os keeps
		// it: os.IsNotExist reads it by identity, and the text is os's.
		return handle, false, lastErr //nolint:wrapcheck // see above
	}

	if lastErr == syscall.ERROR_ALREADY_EXISTS {
		alreadyExists = true
	}

	return handle, alreadyExists, nil
}

// accessMode maps Go os.O_* flags to Windows desired access flags.
func accessMode(flag int) uint32 {
	var access uint32

	// O_WRONLY|O_RDWR, which is neither, gets no access at all, as
	// syscall.Open gives it: a handle that can only be queried.
	switch flag & (os.O_RDONLY | os.O_WRONLY | os.O_RDWR) {
	case os.O_RDONLY:
		access = syscall.GENERIC_READ
	case os.O_WRONLY:
		access = syscall.GENERIC_WRITE
	case os.O_RDWR:
		access = syscall.GENERIC_READ | syscall.GENERIC_WRITE
	}

	if flag&os.O_CREATE != 0 {
		access |= syscall.GENERIC_WRITE
	}

	if flag&os.O_APPEND != 0 {
		if flag&os.O_TRUNC == 0 {
			access &^= syscall.GENERIC_WRITE
		}

		access |= appendAccess
	}

	return access
}

// creationDisposition maps Go os.O_* flags to Windows creation disposition.
func creationDisposition(flag int) uint32 {
	switch {
	case flag&(os.O_CREATE|os.O_EXCL) == (os.O_CREATE | os.O_EXCL):
		return syscall.CREATE_NEW
	case flag&os.O_CREATE != 0:
		return syscall.OPEN_ALWAYS
	default:
		return syscall.OPEN_EXISTING
	}
}

// fileAttributes maps Go flags and permissions to Windows file attributes.
func fileAttributes(flag int, perm os.FileMode) uint32 {
	var attrs uint32 = syscall.FILE_ATTRIBUTE_NORMAL

	if perm&ownerWrite == 0 {
		attrs = syscall.FILE_ATTRIBUTE_READONLY
	}

	// Prevent following symlinks during exclusive creation, matching Go's
	// internal syscall.Open behavior.
	if flag&(os.O_CREATE|os.O_EXCL) == (os.O_CREATE | os.O_EXCL) {
		attrs |= syscall.FILE_FLAG_OPEN_REPARSE_POINT
	}

	// Allow opening directories for reading.
	switch flag & (os.O_RDONLY | os.O_WRONLY | os.O_RDWR) {
	case os.O_WRONLY, os.O_RDWR:
	default:
		attrs |= syscall.FILE_FLAG_BACKUP_SEMANTICS
	}

	if flag&os.O_SYNC != 0 {
		attrs |= fileFlagWriteThrough
	}

	return attrs | fileFlags(flag)
}

// fileFlags is the FILE_FLAG_* part of an open flag.
func fileFlags(flag int) uint32 {
	return uint32(flag) & fileFlagsMask // #nosec G115 -- the high bits are what is kept
}
