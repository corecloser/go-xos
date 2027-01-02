// Package xos opens files so that they can be renamed or removed while they
// are open, on Windows as on every other platform.
//
// On Windows, a file opened with os cannot be renamed or removed until it is
// closed. A file opened with xos can: xos opens it with the FILE_SHARE_DELETE
// share mode, which os does not ask for. On every other platform files
// already behave this way, and each function here is the os function of the
// same name, called as it is.
//
// # What is in it
//
// xos has the functions of os that open a file by its path, and [Rename].
// Each has the name it has in os, takes the same arguments and returns the
// same results and errors. What changes on Windows:
//
//   - [Open], [OpenFile], [Create] and [CreateTemp] return a file that can
//     be renamed or removed while it is open.
//   - [ReadFile], [WriteFile], [ReadDir], [Truncate] and [CopyFS] open a
//     file or a directory for the time of the call, and block no rename or
//     removal during it.
//   - [DirFS] returns a file system whose files are opened the same way.
//   - [OpenRoot] returns an [os.Root] whose directory can be renamed or
//     removed while the Root is open. The files opened through a Root, Go
//     itself opens with the share mode.
//   - [Rename] replaces a file that is open, where the volume allows it.
//
// What os does without keeping a file open is not in this package, and is
// called from os as it is: [os.Stat], [os.Remove], [os.Mkdir],
// [os.MkdirTemp] and the others.
//
// # Limits on Windows
//
//   - Every holder of a file must have opened it with the share mode. A
//     file that another program, or this one through os, opened without it
//     stays locked until that handle is closed.
//   - Replacing a file that is open needs a volume that has the rename with
//     POSIX semantics, which is NTFS. [Rename] says what happens elsewhere.
//   - A directory that contains an open file cannot be renamed, however the
//     file was opened.
//
// # Where it differs from os on Windows
//
// On Windows each function is Go's own source, copied into the files named
// go_*_windows.go, with one change: the share mode, in the copy of
// syscall.Open. A copy cannot call what os keeps unexported, so every
// function that opens a file differs from os in three places:
//
//   - Long paths. os puts the \\?\ prefix on a long path when the process
//     cannot opt into long paths, which is Windows before 10.0.15063. xos
//     adds no prefix.
//   - O_APPEND. [os.NewFile] does not record that a file was opened for
//     appending, so [OpenFile] sets the unexported mark of [os.File] itself,
//     and returns an error when that field is not as it expects.
//   - Overlapped I/O. Given a handle through os.NewFile, Go asks the system
//     whether it is overlapped, one more call for each open. In some
//     releases Go also leaves the handle's completion notification modes as
//     they are, where os.OpenFile sets FILE_SKIP_COMPLETION_PORT_ON_SUCCESS:
//     a file opened with O_FILE_FLAG_OVERLAPPED then waits on the completion
//     port for an operation that completed at once.
//
// [Rename] and [OpenRoot] are written for this package: Go has no source for
// what they do on Windows. The Root that OpenRoot returns is not always
// named as os.OpenRoot names it, as its documentation says.
package xos
