//go:build windows

// Copyright 2009 The Go Authors. All rights reserved.
// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE-golang file.

// This file is Go's own source, copied from src/syscall and kept as Go has it, its
// names given their package: it is neither linted nor formatted here, so that
// it reads against its original. Inside a declaration, every line that is not
// Go's is under a comment that starts with "xos:"; a declaration that is not
// Go's has one above it. TestTheCopiesAreGos fails on any other, and on a
// name of Go's package called there when the copy has its own. The comments
// above the exported functions are the package's.

package xos

import (
	"io/fs"
	"syscall"
	"unsafe"
)

// types_windows.go

const (
	_ERROR_INVALID_PARAMETER syscall.Errno = 87
)

const (
	o_DIRECTORY = 0x04000
)

const fileFlagsMask = 0xFFF00000

const validFileFlagsMask = syscall.FILE_FLAG_OPEN_REPARSE_POINT |
	syscall.FILE_FLAG_BACKUP_SEMANTICS |
	syscall.FILE_FLAG_OVERLAPPED |
	_FILE_FLAG_OPEN_NO_RECALL |
	_FILE_FLAG_SESSION_AWARE |
	_FILE_FLAG_POSIX_SEMANTICS |
	_FILE_FLAG_DELETE_ON_CLOSE |
	_FILE_FLAG_SEQUENTIAL_SCAN |
	_FILE_FLAG_NO_BUFFERING |
	_FILE_FLAG_RANDOM_ACCESS |
	_FILE_FLAG_WRITE_THROUGH

const (
	_FILE_WRITE_EA = 0x00000010
)

const (
	_FILE_FLAG_OPEN_NO_RECALL  = 0x00100000
	_FILE_FLAG_SESSION_AWARE   = 0x00800000
	_FILE_FLAG_POSIX_SEMANTICS = 0x01000000
	_FILE_FLAG_DELETE_ON_CLOSE = 0x04000000
	_FILE_FLAG_SEQUENTIAL_SCAN = 0x08000000
	_FILE_FLAG_RANDOM_ACCESS   = 0x10000000
	_FILE_FLAG_NO_BUFFERING    = 0x20000000
	_FILE_FLAG_WRITE_THROUGH   = 0x80000000
)

// syscall_windows.go

func makeInheritSa() *syscall.SecurityAttributes {
	var sa syscall.SecurityAttributes
	sa.Length = uint32(unsafe.Sizeof(sa))
	sa.InheritHandle = 1
	return &sa
}

// xos: named syscallOpen, Open being the package's own.
func syscallOpen(name string, flag int, perm uint32) (fd syscall.Handle, err error) {
	if len(name) == 0 {
		return syscall.InvalidHandle, syscall.ERROR_FILE_NOT_FOUND
	}
	namep, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	accessFlags := flag & (syscall.O_RDONLY | syscall.O_WRONLY | syscall.O_RDWR)
	var access uint32
	switch accessFlags {
	case syscall.O_RDONLY:
		access = syscall.GENERIC_READ
	case syscall.O_WRONLY:
		access = syscall.GENERIC_WRITE
	case syscall.O_RDWR:
		access = syscall.GENERIC_READ | syscall.GENERIC_WRITE
	}
	if flag&syscall.O_CREAT != 0 {
		access |= syscall.GENERIC_WRITE
	}
	if flag&syscall.O_APPEND != 0 {
		// Remove GENERIC_WRITE unless O_TRUNC is set, in which case we need it to truncate the file.
		// We can't just remove FILE_WRITE_DATA because GENERIC_WRITE without FILE_WRITE_DATA
		// starts appending at the beginning of the file rather than at the end.
		if flag&syscall.O_TRUNC == 0 {
			access &^= syscall.GENERIC_WRITE
		}
		// Set all access rights granted by GENERIC_WRITE except for FILE_WRITE_DATA.
		access |= syscall.FILE_APPEND_DATA | syscall.FILE_WRITE_ATTRIBUTES | _FILE_WRITE_EA | syscall.STANDARD_RIGHTS_WRITE | syscall.SYNCHRONIZE
	}
	// xos: FILE_SHARE_DELETE, the reason this copy exists.
	sharemode := uint32(syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE | syscall.FILE_SHARE_DELETE)
	var sa *syscall.SecurityAttributes
	if flag&syscall.O_CLOEXEC == 0 {
		sa = makeInheritSa()
	}
	var attrs uint32 = syscall.FILE_ATTRIBUTE_NORMAL
	if perm&syscall.S_IWRITE == 0 {
		attrs = syscall.FILE_ATTRIBUTE_READONLY
	}
	// fileFlags contains the high 12 bits of flag.
	// This bit range can be used by the caller to specify the file flags
	// passed to CreateFile. It is an error to use if the bits can't be
	// mapped to the supported FILE_FLAG_* constants.
	if fileFlags := uint32(flag) & fileFlagsMask; fileFlags&^validFileFlagsMask == 0 {
		attrs |= fileFlags
	} else {
		// xos: fs.ErrInvalid is oserror.ErrInvalid, internal to Go.
		return syscall.InvalidHandle, fs.ErrInvalid
	}

	switch accessFlags {
	case syscall.O_WRONLY, syscall.O_RDWR:
		// Unix doesn't allow opening a directory with O_WRONLY
		// or O_RDWR, so we don't set the flag in that case,
		// which will make CreateFile fail with ERROR_ACCESS_DENIED.
		// We will map that to EISDIR if the file is a directory.
	default:
		// We might be opening a directory for reading,
		// and CreateFile requires FILE_FLAG_BACKUP_SEMANTICS
		// to work with directories.
		attrs |= syscall.FILE_FLAG_BACKUP_SEMANTICS
	}
	if flag&syscall.O_SYNC != 0 {
		attrs |= _FILE_FLAG_WRITE_THROUGH
	}
	// We don't use CREATE_ALWAYS, because when opening a file with
	// FILE_ATTRIBUTE_READONLY these will replace an existing file
	// with a new, read-only one. See https://go.dev/issue/38225.
	//
	// Instead, we ftruncate the file after opening when O_TRUNC is set.
	var createmode uint32
	switch {
	case flag&(syscall.O_CREAT|syscall.O_EXCL) == (syscall.O_CREAT | syscall.O_EXCL):
		createmode = syscall.CREATE_NEW
		attrs |= syscall.FILE_FLAG_OPEN_REPARSE_POINT // don't follow symlinks
	case flag&syscall.O_CREAT == syscall.O_CREAT:
		createmode = syscall.OPEN_ALWAYS
	default:
		createmode = syscall.OPEN_EXISTING
	}
	h, err := createFile(namep, access, sharemode, sa, createmode, attrs, 0)
	if h == syscall.InvalidHandle {
		if err == syscall.ERROR_ACCESS_DENIED && (attrs&syscall.FILE_FLAG_BACKUP_SEMANTICS == 0) {
			// We should return EISDIR when we are trying to open a directory with write access.
			fa, e1 := syscall.GetFileAttributes(namep)
			if e1 == nil && fa&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 {
				err = syscall.EISDIR
			}
		}
		return h, err
	}
	if flag&o_DIRECTORY != 0 {
		// Check if the file is a directory, else return ENOTDIR.
		var fi syscall.ByHandleFileInformation
		if err := syscall.GetFileInformationByHandle(h, &fi); err != nil {
			syscall.CloseHandle(h)
			return syscall.InvalidHandle, err
		}
		if fi.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY == 0 {
			syscall.CloseHandle(h)
			return syscall.InvalidHandle, syscall.ENOTDIR
		}
	}
	// Ignore O_TRUNC if the file has just been created.
	if flag&syscall.O_TRUNC == syscall.O_TRUNC &&
		(createmode == syscall.OPEN_EXISTING || (createmode == syscall.OPEN_ALWAYS && err == syscall.ERROR_ALREADY_EXISTS)) {
		err = syscall.Ftruncate(h, 0)
		if err == _ERROR_INVALID_PARAMETER {
			// ERROR_INVALID_PARAMETER means truncation is not supported on this file handle.
			// Unix's O_TRUNC specification says to ignore O_TRUNC on named pipes and terminal devices.
			// We do the same here.
			if t, err1 := syscall.GetFileType(h); err1 == nil && (t == syscall.FILE_TYPE_PIPE || t == syscall.FILE_TYPE_CHAR) {
				err = nil
			}
		}
		if err != nil {
			syscall.CloseHandle(h)
			return syscall.InvalidHandle, err
		}
	}
	return h, nil
}

// zsyscall_windows.go

const (
	errnoERROR_IO_PENDING = 997
)

var (
	errERROR_IO_PENDING error = syscall.Errno(errnoERROR_IO_PENDING)
	errERROR_EINVAL     error = syscall.EINVAL
)

func errnoErr(e syscall.Errno) error {
	switch e {
	case 0:
		return errERROR_EINVAL
	case errnoERROR_IO_PENDING:
		return errERROR_IO_PENDING
	}
	// TODO: add more here, after collecting data on the common
	// error values see on Windows. (perhaps when running
	// all.bat?)
	return e
}

// xos: kernel32 is the package's own handle on the library.
var procCreateFileW = kernel32.NewProc("CreateFileW")

func createFile(name *uint16, access uint32, mode uint32, sa *syscall.SecurityAttributes, createmode uint32, attrs uint32, templatefile int32) (handle syscall.Handle, err error) {
	r0, _, e1 := syscall.SyscallN(procCreateFileW.Addr(), uintptr(unsafe.Pointer(name)), uintptr(access), uintptr(mode), uintptr(unsafe.Pointer(sa)), uintptr(createmode), uintptr(attrs), uintptr(templatefile))
	handle = syscall.Handle(r0)
	if handle == syscall.InvalidHandle || e1 == syscall.ERROR_ALREADY_EXISTS {
		err = errnoErr(e1)
	}
	return
}

// xos: kernel32 is the package's own handle on the library.
var procSetFileInformationByHandle = kernel32.NewProc("SetFileInformationByHandle")

func setFileInformationByHandle(handle syscall.Handle, fileInformationClass uint32, buf unsafe.Pointer, bufsize uint32) (err error) {
	r1, _, e1 := syscall.SyscallN(procSetFileInformationByHandle.Addr(), uintptr(handle), uintptr(fileInformationClass), uintptr(buf), uintptr(bufsize))
	if r1 == 0 {
		err = errnoErr(e1)
	}
	return
}
