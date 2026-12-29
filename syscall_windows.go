//go:build windows

package xos

import "syscall"

// What Rename needs of the Windows API that Go's syscall package does not
// have. Go's own os takes these from internal/syscall/windows, which nothing
// outside the standard library can import. The values are Windows's, from
// winnt.h and winbase.h.

// kernel32 is loaded from the system directory alone: syscall lists
// kernel32.dll among the system libraries itself, under that exact name.
//
//nolint:gochecknoglobals // a lazily bound system library
var kernel32 = syscall.NewLazyDLL("kernel32.dll")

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
