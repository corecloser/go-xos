# xos

The calls of the standard library's `os` that open a file by its path, and
`Rename`, with one difference on Windows: every file `xos` opens or creates
carries `FILE_SHARE_DELETE`, so another process can rename or delete the file
while this one holds it, as it can on every other platform. `Rename` replaces
a file readers hold open, through the POSIX-semantics rename where the volume
has it. Everything else of each call is `os`'s: the same name, the same
errors, checked against `os` on the same filesystem state on every platform.

| `xos` has | For |
|---|---|
| `Open`, `OpenFile`, `Create`, `CreateTemp` | a file the caller holds |
| `DirFS` | a file system whose files the caller holds |
| `ReadFile`, `WriteFile`, `ReadDir`, `Truncate`, `CopyFS` | a file held for the length of the call |
| `Rename` | replacing a file that is held open |

What `os` does without holding a file open is not here: `os.Stat`,
`os.Remove`, `os.Mkdir`, `os.MkdirTemp` and the rest are called as they are.
So is `os.Root`: the files opened through one, Go itself opens with the share
mode. It does not open that way the directory a `Root` is opened on, which
cannot be renamed or removed on Windows while the `Root` is open.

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
