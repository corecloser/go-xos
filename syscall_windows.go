//go:build windows

package xos

import (
	"syscall"
	"unsafe"
)

// What xos needs of the Windows API that Go's syscall package does not have.
// Go's own os takes these from internal/syscall/windows, which nothing
// outside the standard library can import. The values are Windows's, from
// winnt.h, winbase.h and winerror.h.

// kernel32 is loaded from the system directory alone: syscall lists
// kernel32.dll among the system libraries itself, under that exact name.
//
// Two calls are bound here, for Rename. SetFileInformationByHandle is not in
// syscall. GetFileInformationByHandle is, and is bound here all the same for
// how its result is read (see done).
//
//nolint:gochecknoglobals // a lazily bound system library
var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procSetFileInformationByHandle = kernel32.NewProc("SetFileInformationByHandle")
	procGetFileInformationByHandle = kernel32.NewProc("GetFileInformationByHandle")
)

const (
	// shareMode is the share mode of every handle xos opens.
	shareMode = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE | syscall.FILE_SHARE_DELETE

	// accessDelete is the DELETE access right.
	accessDelete = 0x00010000

	// fileRenameInfoEx is the FileRenameInfoEx class of
	// SetFileInformationByHandle, and the two flags its FILE_RENAME_INFO
	// takes here.
	fileRenameInfoEx          = 22
	fileRenameReplaceIfExists = 0x1
	fileRenamePOSIXSemantics  = 0x2
)

// done is the error of a call that returns a BOOL: none when the BOOL is
// true. A BOOL is 32 bits, and on 64-bit Windows the upper half of the
// register it comes back in is undefined: a kernel32 that something hooks
// may leave anything there, and a result read whole would then take a
// failure for a success. syscall's own wrappers read it whole.
func done(result uintptr, lastErr syscall.Errno) error {
	if uint32(result) != 0 { // #nosec G115 -- the low half is the BOOL
		return nil
	}

	// A failure that left no error code is still a failure.
	if lastErr == 0 {
		return syscall.EINVAL
	}

	return lastErr
}

// setFileInformationByHandle is SetFileInformationByHandle.
func setFileInformationByHandle(handle syscall.Handle, class uint32, info unsafe.Pointer, size uint32) error {
	result, _, lastErr := syscall.SyscallN(
		procSetFileInformationByHandle.Addr(),
		uintptr(handle),
		uintptr(class),
		uintptr(info),
		uintptr(size),
	)

	return done(result, lastErr)
}

// getFileInformationByHandle is GetFileInformationByHandle.
func getFileInformationByHandle(handle syscall.Handle, about *syscall.ByHandleFileInformation) error {
	result, _, lastErr := syscall.SyscallN(
		procGetFileInformationByHandle.Addr(),
		uintptr(handle),
		uintptr(unsafe.Pointer(about)), // #nosec G103 -- the struct is what the call fills
	)

	return done(result, lastErr)
}
