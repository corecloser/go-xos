package xos

import "os"

const (
	minReadBuf = 512

	// defaultPerm is the standard Unix permission for os.Create (before umask).
	defaultPerm os.FileMode = 0o666

	// tempFilePerm is os.CreateTemp's.
	tempFilePerm os.FileMode = 0o600

	// copyDirPerm is what os.CopyFS makes a directory with (before umask).
	copyDirPerm os.FileMode = 0o777
)
