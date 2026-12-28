// Originally from go stdlib:
//
// Copyright 2009 The Go Authors. All rights reserved.
// Copyright 2016 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE-golang file.

//nolint:wrapcheck // mirrors os.DirFS and os.CopyFS: their errors as the standard library has them
package xos

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// DirFS returns a file system (an fs.FS) for the tree of files rooted at the
// directory dir, as os.DirFS does, with the files it opens opened as [Open]
// opens them.
//
// As with os.DirFS, DirFS("/prefix") only guarantees that the Open calls it
// makes to the operating system will begin with "/prefix": a symbolic link in
// the tree that points outside it is followed, and the root of the fs.FS
// returned for a relative path is affected by later calls to os.Chdir.
//
// The directory dir must not be "".
//
// The result implements [io/fs.StatFS], [io/fs.ReadFileFS], [io/fs.ReadDirFS],
// and [io/fs.ReadLinkFS].
func DirFS(dir string) fs.FS {
	return dirFS(dir)
}

var (
	_ fs.StatFS     = dirFS("")
	_ fs.ReadFileFS = dirFS("")
	_ fs.ReadDirFS  = dirFS("")
	_ fs.ReadLinkFS = dirFS("")
)

// errEmptyRoot has os's own text for it.
var errEmptyRoot = errors.New("os: DirFS with empty root")

type dirFS string

// named gives an error the name the caller asked for: dir is in the form of
// the platform and name is slash-separated, and join mixes the two.
func named(err error, name string) error {
	if pathErr, is := errors.AsType[*os.PathError](err); is {
		pathErr.Path = name
	}

	return err
}

func (dir dirFS) Open(name string) (fs.File, error) {
	fullname, err := dir.join(name)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: name, Err: err}
	}

	file, err := Open(fullname)
	if err != nil {
		return nil, named(err, name)
	}

	return file, nil
}

func (dir dirFS) ReadFile(name string) ([]byte, error) {
	fullname, err := dir.join(name)
	if err != nil {
		return nil, &os.PathError{Op: "readfile", Path: name, Err: err}
	}

	data, err := ReadFile(fullname)
	if err != nil {
		return nil, named(err, name)
	}

	return data, nil
}

func (dir dirFS) ReadDir(name string) ([]os.DirEntry, error) {
	fullname, err := dir.join(name)
	if err != nil {
		return nil, &os.PathError{Op: "readdir", Path: name, Err: err}
	}

	entries, err := ReadDir(fullname)
	if err != nil {
		return nil, named(err, name)
	}

	return entries, nil
}

func (dir dirFS) Stat(name string) (fs.FileInfo, error) {
	fullname, err := dir.join(name)
	if err != nil {
		return nil, &os.PathError{Op: "stat", Path: name, Err: err}
	}

	info, err := os.Stat(fullname)
	if err != nil {
		return nil, named(err, name)
	}

	return info, nil
}

func (dir dirFS) Lstat(name string) (fs.FileInfo, error) {
	fullname, err := dir.join(name)
	if err != nil {
		return nil, &os.PathError{Op: "lstat", Path: name, Err: err}
	}

	info, err := os.Lstat(fullname)
	if err != nil {
		return nil, named(err, name)
	}

	return info, nil
}

func (dir dirFS) ReadLink(name string) (string, error) {
	fullname, err := dir.join(name)
	if err != nil {
		return "", &os.PathError{Op: "readlink", Path: name, Err: err}
	}

	target, err := os.Readlink(fullname)
	if err != nil {
		return "", named(err, name)
	}

	return target, nil
}

// join returns the path for name in dir.
func (dir dirFS) join(name string) (string, error) {
	if dir == "" {
		return "", errEmptyRoot
	}

	name, err := filepath.Localize(name)
	if err != nil {
		return "", os.ErrInvalid
	}

	return joinPath(string(dir), name), nil
}

// CopyFS copies the file system fsys into the directory dir, creating dir if
// necessary, as os.CopyFS does, with the files it writes created as
// [OpenFile] creates them.
//
// Files are created with mode 0o666 plus any execute permissions from the
// source, and directories are created with mode 0o777 (before umask).
//
// CopyFS will not overwrite existing files. If a file name in fsys already
// exists in the destination, CopyFS will return an error such that
// errors.Is(err, fs.ErrExist) will be true.
//
// Symbolic links in dir are followed.
//
// New files added to fsys (including if dir is a subdirectory of fsys) while
// CopyFS is running are not guaranteed to be copied.
//
// Copying stops at and returns the first error encountered.
func CopyFS(dir string, fsys fs.FS) error {
	return fs.WalkDir(fsys, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		local, err := filepath.Localize(path)
		if err != nil {
			return err
		}

		newPath := joinPath(dir, local)

		// What follows a link in dir, and what makes a directory any user
		// may enter, is os.CopyFS's contract: "Symbolic links in dir are
		// followed", "directories are created with mode 0o777".
		//nolint:exhaustive // every other type is the default's
		switch entry.Type() {
		case os.ModeDir:
			return os.MkdirAll(newPath, copyDirPerm) // #nosec G301 G122 -- see above
		case os.ModeSymlink:
			target, err := fs.ReadLink(fsys, path)
			if err != nil {
				return err
			}

			return os.Symlink(target, newPath) // #nosec G122 -- see above
		case 0:
			return copyFile(fsys, path, newPath)
		default:
			return &os.PathError{Op: "CopyFS", Path: path, Err: os.ErrInvalid}
		}
	})
}

// copyFile copies the regular file path of fsys to newPath, which must not
// exist.
func copyFile(fsys fs.FS, path, newPath string) error {
	source, err := fsys.Open(path)
	if err != nil {
		return err
	}

	defer func() { _ = source.Close() }()

	info, err := source.Stat()
	if err != nil {
		return err
	}

	written, err := OpenFile(newPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, defaultPerm|info.Mode()&os.ModePerm)
	if err != nil {
		return err
	}

	if _, err := io.Copy(written, source); err != nil {
		_ = written.Close()

		return &os.PathError{Op: "Copy", Path: newPath, Err: err}
	}

	return written.Close()
}
