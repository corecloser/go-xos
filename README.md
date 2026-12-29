# xos

The calls of the standard library's `os` that open a file by its path, and
`Rename`, with one difference on Windows: every file `xos` opens or creates
carries `FILE_SHARE_DELETE`, so another process can rename or delete the file
while this one holds it, as it can on every other platform. `Rename` replaces
a file readers hold open, through the POSIX-semantics rename where the volume
has it. Everything else of each call is `os`'s: outside Windows each function
is its `os` namesake, called as it is, and on Windows it is Go's own source,
copied with the share mode changed.

| `xos` has | For |
|---|---|
| `Open`, `OpenFile`, `Create`, `CreateTemp` | a file the caller holds |
| `DirFS` | a file system whose files the caller holds |
| `OpenRoot` | an `os.Root`, whose directory the caller holds |
| `ReadFile`, `WriteFile`, `ReadDir`, `Truncate`, `CopyFS` | a file held for the length of the call |
| `Rename` | replacing a file that is held open |

What `os` does without holding a file open is not here: `os.Stat`,
`os.Remove`, `os.Mkdir`, `os.MkdirTemp` and the rest are called as they are.

`OpenRoot` returns an `os.Root` whose directory can be renamed or removed
while the `Root` is open, which `os.OpenRoot` does not allow on Windows. The
files opened through a `Root`, Go itself opens with the share mode. On Windows
the `Root`'s `Name` is the directory's full path, or, for a volume and for a
directory that is not opened through the one it is in (a junction, a link that
leaves its directory, a name under `\\?\`), a name the documentation of
`OpenRoot` gives. Windows itself renames no directory that holds an open file,
however it was opened.

```go
import "go.farcloser.world/xos"

f, err := xos.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
err = xos.WriteFile(path, data, 0o644)
```

A program that opens, creates, renames or reads files that another process may
replace under it uses `xos` where it would use `os`.

## Developing

Every workflow runs through `just`: `just lint`, `just test`, `just fix`;
`just --list` shows the rest. The contributor rules are in `AGENTS.md`.
