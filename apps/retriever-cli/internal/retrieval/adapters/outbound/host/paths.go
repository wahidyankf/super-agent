package host

import "os"

// statPath and lstatPath are the file-system reads of the path checks. The defaults are the real calls, and a unit test
// replaces them with a file tree.
//
//nolint:gochecknoglobals // a test seam: a unit test replaces it to reach a failure path without the real effect.
var (
	statPath  = os.Stat
	lstatPath = os.Lstat
)

// RegularFileExists reports whether a regular file exists at path.
func RegularFileExists(path string) bool {
	info, err := statPath(path)
	return err == nil && info.Mode().IsRegular()
}

// RealDirExists reports whether path is a real folder. The link itself is described, never followed, so a symbolic
// link to a folder is not a folder.
func RealDirExists(path string) bool {
	info, err := lstatPath(path)
	return err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0
}

// RealSymlinkExists reports whether path is a symbolic link. The link itself is described, never followed.
func RealSymlinkExists(path string) bool {
	info, err := lstatPath(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
