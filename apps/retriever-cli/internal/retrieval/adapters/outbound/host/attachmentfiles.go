package host

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/markdownfiles"
)

// The attachment disk. A download writes one local file, replacing a regular file through a temporary file and a rename,
// the way the export sink does, and it refuses a path that is a folder, a link, or not one plain name. An upload reads the
// size of a regular file and opens it. Each call is a field, so a unit test replaces the disk with fakes.

// folderMode is the permission of a folder that a download creates.
const folderMode fs.FileMode = 0o755

// fileMode is the permission of a downloaded file: readable by everyone, writable by its owner.
const fileMode fs.FileMode = 0o644

// tempPattern names the temporary file of one write.
const tempPattern = ".attachment-*.tmp"

// AttachmentFiles is the local disk of the attachment commands. It implements ports.AttachmentFiles.
type AttachmentFiles struct {
	Lstat      func(name string) (fs.FileInfo, error)
	Stat       func(name string) (fs.FileInfo, error)
	OpenFile   func(name string) (io.ReadCloser, error)
	MkdirAll   func(path string, perm fs.FileMode) error
	CreateTemp func(dir, pattern string) (markdownfiles.TempFile, error)
	Rename     func(oldpath, newpath string) error
	Remove     func(name string) error
}

// NewAttachmentFiles returns the attachment disk over the real files of the operating system.
func NewAttachmentFiles() AttachmentFiles {
	return AttachmentFiles{
		Lstat:      os.Lstat,
		Stat:       os.Stat,
		OpenFile:   openRead,
		MkdirAll:   os.MkdirAll,
		CreateTemp: createTemp,
		Rename:     os.Rename,
		Remove:     os.Remove,
	}
}

// openRead opens a file for reading. It is the real open of an upload file.
func openRead(name string) (io.ReadCloser, error) {
	file, err := os.Open(name) //nolint:gosec // the command opens the file the user names
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller maps every open failure to one unavailable file
	}
	return file, nil
}

// CheckTarget refuses a download path that is not one plain file name, and a path that names a folder, a link, or any
// entry other than a regular file. A missing file is accepted. It changes nothing.
func (f AttachmentFiles) CheckTarget(path string) error {
	if !plainTarget(path) {
		return contract.ErrLocalPathRefused
	}
	info, err := f.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return contract.ErrLocalPathRefused
	case info.Mode().IsRegular():
		return nil
	}
	return contract.ErrLocalPathRefused
}

// plainTarget reports whether a path ends in one plain name: not empty, not a dot name, and not a folder path.
func plainTarget(path string) bool {
	if strings.HasSuffix(path, "/") || strings.HasSuffix(path, string(filepath.Separator)) {
		return false
	}
	name := filepath.Base(path)
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "\\\x00")
}

// WriteTarget stores data at path. The folder is made when it is missing. The bytes go to a temporary file in that folder,
// which is renamed over the target, so a reader never sees a part of the file. A failed step removes the temporary file.
// The target is checked again just before the rename, with the rule of CheckTarget, so a path that became a folder or a
// link after the command checked it is refused, and the temporary file is removed.
func (f AttachmentFiles) WriteTarget(_ context.Context, path string, data []byte) (string, error) {
	dir := filepath.Dir(path)
	if err := f.MkdirAll(dir, folderMode); err != nil {
		return "", contract.ErrAttachmentWriteFailed
	}
	tmp, err := f.CreateTemp(dir, tempPattern)
	if err != nil {
		return "", contract.ErrAttachmentWriteFailed
	}
	if err := stageTemp(tmp, data); err != nil {
		_ = f.Remove(tmp.Name()) //nolint:errcheck // a failed cleanup must not hide the write error the caller gets
		return "", contract.ErrAttachmentWriteFailed
	}
	if err := f.CheckTarget(path); err != nil {
		_ = f.Remove(tmp.Name()) //nolint:errcheck // a failed cleanup must not hide the refusal the caller gets
		return "", err
	}
	if err := f.Rename(tmp.Name(), path); err != nil {
		_ = f.Remove(tmp.Name()) //nolint:errcheck // a failed cleanup must not hide the write error the caller gets
		return "", contract.ErrAttachmentWriteFailed
	}
	return path, nil
}

// stageTemp writes data to the temporary file, sets its mode, and closes it. A failed step still closes the file.
func stageTemp(tmp markdownfiles.TempFile, data []byte) error {
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Chmod(fileMode); err != nil {
		return errors.Join(err, tmp.Close())
	}
	return tmp.Close()
}

// Size returns the size of the regular file at path. A missing file, or one that is not regular, is unavailable.
func (f AttachmentFiles) Size(path string) (int64, error) {
	info, err := f.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0, contract.ErrLocalFileUnavailable
	}
	return info.Size(), nil
}

// Open opens the regular file at path for reading. A file that will not open is unavailable.
func (f AttachmentFiles) Open(path string) (io.ReadCloser, error) {
	rc, err := f.OpenFile(path)
	if err != nil {
		return nil, contract.ErrLocalFileUnavailable
	}
	return rc, nil
}
