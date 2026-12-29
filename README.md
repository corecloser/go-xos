# xos

On Windows, a file that a Go program has open cannot be renamed or deleted
until it is closed. On Linux and macOS it can. `xos` removes that difference:
a file opened with `xos` can be renamed or deleted while it is open, on
Windows too.

Use it in place of `os` wherever a file you have open may be replaced or
removed: a configuration file that gets rewritten, a log that gets rotated, a
temporary directory cleaned up while a file in it is still open.

```go
import (
	"os"

	"go.farcloser.world/xos"
)

// Open with xos where you would open with os.
f, err := xos.Open("settings.json")
if err != nil {
	return err
}
defer f.Close()

// While f is open, this program or another one can replace the file.
// f keeps reading the old content until it is closed.
err = xos.Rename("settings.json.new", "settings.json")

// Or delete it.
err = os.Remove("settings.json")
```

With `os.Open` on the first line, Windows refuses both: the replacement with
"Access is denied.", the deletion with "The process cannot access the file
because it is being used by another process."

## What is in it

`xos` has the functions of `os` that open a file, and `Rename`. Each has the
name it has in `os`, takes the same arguments and returns the same results and
errors, so switching is a change of package name.

| Function | What changes on Windows |
|---|---|
| `Open`, `OpenFile`, `Create`, `CreateTemp` | The file you get can be renamed or deleted while you keep it open. |
| `ReadFile`, `WriteFile`, `ReadDir`, `Truncate`, `CopyFS` | They open a file or a directory only for the time of the call, and block no rename or deletion during it. |
| `DirFS` | The files of the `fs.FS` it returns are opened the same way. |
| `OpenRoot` | The directory of the `os.Root` it returns can be renamed or deleted while the root is open. |
| `Rename` | It replaces the destination even when the destination is open. |

The rest of `os` keeps no file open, so there is nothing to change: call
`os.Stat`, `os.Remove`, `os.Mkdir`, `os.MkdirTemp` and the others as they are.

On Linux and macOS files already behave this way, and each function of `xos`
is the `os` function of the same name, called as it is.

## Limits

All of them are on Windows.

- **Every program that has the file open must have opened it this way.** `xos`
  decides for the files it opens. A file that another program opened the usual
  Windows way stays locked until that program closes it. So does a file your
  own program opened with `os`.
- **Replacing an open file needs NTFS.** On FAT, exFAT and some network shares,
  `Rename` does what `os.Rename` does, and fails when the destination is open.
- **A directory that contains an open file cannot be renamed.** Windows refuses
  it, however the file was opened.
- **`OpenRoot` names its root differently.** `Root.Name` returns the
  directory's full path, where `os.OpenRoot` returns the name it was given. A
  junction, a link that leaves its directory, a path under `\\?\` and the root
  of a volume are handled apart: the documentation of `OpenRoot` says how.
- **Appending relies on a detail inside Go.** For a file opened with
  `O_APPEND`, `xos` sets a private field of `os.File`. If a Go release renames
  or removes that field, `OpenFile` with `O_APPEND` returns an error.

`OpenFile` differs from `os.OpenFile` in two more ways on Windows: long paths
before Windows 10 version 1703, and overlapped I/O. The
[package documentation](https://pkg.go.dev/go.farcloser.world/xos?GOOS=windows)
describes both.

## Install

```sh
go get go.farcloser.world/xos
```

`xos` needs Go 1.27 or later.

## How it works

Windows lets a program that opens a file say whether others may rename or
delete it meanwhile: the `FILE_SHARE_DELETE` share mode. Go's `os` does not ask
for it.

On Windows, `xos` is Go's own source code for these functions, copied with
that one mode added. A test compares the copy with the source of the Go
release it runs on, and fails on a line that is neither Go's nor marked as a
change of ours.

`Rename` and `OpenRoot` are written for `xos`: Go has no code for what they do
on Windows. To replace a file that is open, `Rename` uses the rename with
POSIX semantics that NTFS offers.

## Developing

Every workflow runs through `just`: `just lint`, `just test`, `just fix`;
`just --list` shows the rest.
