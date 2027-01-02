package host

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/markdownfiles"
)

// attachInfo is a fake file info with a mode and a size.
type attachInfo struct {
	mode fs.FileMode
	size int64
}

func (i attachInfo) Name() string       { return "file" }
func (i attachInfo) Size() int64        { return i.size }
func (i attachInfo) Mode() fs.FileMode  { return i.mode }
func (i attachInfo) ModTime() time.Time { return time.Time{} }
func (i attachInfo) IsDir() bool        { return i.mode.IsDir() }
func (i attachInfo) Sys() any           { return nil }

// attachTemp is an in-memory temporary file. Each failure field makes its step fail.
type attachTemp struct {
	name      string
	data      []byte
	writeErr  error
	chmodErr  error
	closeErr  error
	chmodMode fs.FileMode
	closed    bool
}

func (f *attachTemp) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	f.data = append(f.data, p...)
	return len(p), nil
}

func (f *attachTemp) Name() string { return f.name }

func (f *attachTemp) Chmod(mode fs.FileMode) error {
	f.chmodMode = mode
	return f.chmodErr
}

func (f *attachTemp) Close() error {
	f.closed = true
	return f.closeErr
}

// attachDisk returns a disk of fakes that succeed. Each test changes the fields it needs.
type attachDisk struct {
	lstatInfo fs.FileInfo
	lstatErr  error
	statInfo  fs.FileInfo
	statErr   error
	openErr   error
	mkdirErr  error
	temp      *attachTemp
	tempErr   error
	renameErr error
	removeErr error
	calls     []string
	renamed   string
	removed   string
	mkdirPath string
}

// files returns the AttachmentFiles over the fake disk.
func (d *attachDisk) files() AttachmentFiles {
	return AttachmentFiles{
		Lstat: func(name string) (fs.FileInfo, error) {
			d.calls = append(d.calls, "lstat:"+name)
			return d.lstatInfo, d.lstatErr
		},
		Stat: func(name string) (fs.FileInfo, error) {
			d.calls = append(d.calls, "stat:"+name)
			return d.statInfo, d.statErr
		},
		OpenFile: func(name string) (io.ReadCloser, error) {
			d.calls = append(d.calls, "open:"+name)
			if d.openErr != nil {
				return nil, d.openErr
			}
			return io.NopCloser(strings.NewReader("x")), nil
		},
		MkdirAll: func(path string, _ fs.FileMode) error {
			d.mkdirPath = path
			return d.mkdirErr
		},
		CreateTemp: func(dir, pattern string) (markdownfiles.TempFile, error) {
			d.calls = append(d.calls, "temp:"+dir+":"+pattern)
			if d.tempErr != nil {
				return nil, d.tempErr
			}
			return d.temp, nil
		},
		Rename: func(oldpath, newpath string) error {
			d.renamed = oldpath + "->" + newpath
			return d.renameErr
		},
		Remove: func(name string) error {
			d.removed = name
			return d.removeErr
		},
	}
}

// newAttachDisk returns a disk where the target does not exist and every step succeeds.
func newAttachDisk() *attachDisk {
	return &attachDisk{lstatErr: fs.ErrNotExist, temp: &attachTemp{name: "out/.attachment-1.tmp"}}
}

// TestCheckTargetRefusesAFolderAndALink checks that a download path that names a folder, a link, or another kind of
// entry is refused, and that the refusal changes nothing.
func TestCheckTargetRefusesAFolderAndALink(t *testing.T) {
	t.Parallel()

	for name, mode := range map[string]fs.FileMode{"folder": fs.ModeDir | 0o755, "link": fs.ModeSymlink | 0o777, "pipe": fs.ModeNamedPipe} {
		d := newAttachDisk()
		d.lstatInfo = attachInfo{mode: mode}
		d.lstatErr = nil
		if err := d.files().CheckTarget("out/x.bin"); !errors.Is(err, contract.ErrLocalPathRefused) {
			t.Fatalf("%s: error = %v; want ErrLocalPathRefused", name, err)
		}
	}
}

// TestCheckTargetRefusesAPathItCannotLookAt checks that a path the disk cannot look at is refused, not replaced.
func TestCheckTargetRefusesAPathItCannotLookAt(t *testing.T) {
	t.Parallel()

	d := newAttachDisk()
	d.lstatErr = errors.New("permission denied")
	if err := d.files().CheckTarget("out/x.bin"); !errors.Is(err, contract.ErrLocalPathRefused) {
		t.Fatalf("error = %v; want ErrLocalPathRefused", err)
	}
}

// TestCheckTargetAcceptsAMissingFileAndARegularFile checks the two targets that a download may write: a new file, and a
// regular file that the write replaces.
func TestCheckTargetAcceptsAMissingFileAndARegularFile(t *testing.T) {
	t.Parallel()

	if err := newAttachDisk().files().CheckTarget("out/x.bin"); err != nil {
		t.Fatalf("missing file: %v", err)
	}
	d := newAttachDisk()
	d.lstatInfo = attachInfo{mode: 0o644}
	d.lstatErr = nil
	if err := d.files().CheckTarget("out/x.bin"); err != nil {
		t.Fatalf("regular file: %v", err)
	}
}

// TestCheckTargetRefusesBadNames checks that a path that is not one plain file name is refused before the disk is asked.
func TestCheckTargetRefusesBadNames(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"", "out/", ".", "..", "out/.."} {
		d := newAttachDisk()
		if err := d.files().CheckTarget(path); !errors.Is(err, contract.ErrLocalPathRefused) || len(d.calls) != 0 {
			t.Fatalf("path %q: error = %v, calls = %v; want a refusal and no look", path, err, d.calls)
		}
	}
}

// TestWriteTargetReplacesTheFileThroughATemporaryFile checks a write: the folder is made, the bytes go to a temporary file
// in it, the mode is set, and the file is renamed to the target. The target's path is returned.
func TestWriteTargetReplacesTheFileThroughATemporaryFile(t *testing.T) {
	t.Parallel()

	disk := newAttachDisk()
	got, err := disk.files().WriteTarget(context.Background(), "out/x.bin", []byte("bytes"))
	if err != nil || got != "out/x.bin" {
		t.Fatalf("WriteTarget = %q, %v; want out/x.bin", got, err)
	}
	if disk.mkdirPath != "out" || string(disk.temp.data) != "bytes" || disk.temp.chmodMode != 0o644 || !disk.temp.closed {
		t.Fatalf("folder %q, data %q, mode %v, closed %v; want the write in order", disk.mkdirPath, disk.temp.data, disk.temp.chmodMode, disk.temp.closed)
	}
	if disk.renamed != "out/.attachment-1.tmp->out/x.bin" || disk.removed != "" {
		t.Fatalf("renamed %q, removed %q; want one rename and no removal", disk.renamed, disk.removed)
	}
}

// TestWriteTargetRemovesTheTemporaryFileWhenAStepFails checks that each failed step removes the temporary file and keeps
// the write error, so no partial file is left in the folder.
func TestWriteTargetRemovesTheTemporaryFileWhenAStepFails(t *testing.T) {
	t.Parallel()

	steps := map[string]func(*attachDisk){
		"write":  func(disk *attachDisk) { disk.temp.writeErr = errors.New("disk full") },
		"chmod":  func(disk *attachDisk) { disk.temp.chmodErr = errors.New("denied") },
		"close":  func(disk *attachDisk) { disk.temp.closeErr = errors.New("flush") },
		"rename": func(disk *attachDisk) { disk.renameErr = errors.New("busy") },
	}
	for name, fail := range steps {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			disk := newAttachDisk()
			fail(disk)
			_, err := disk.files().WriteTarget(context.Background(), "out/x.bin", []byte("bytes"))
			if !errors.Is(err, contract.ErrAttachmentWriteFailed) {
				t.Fatalf("error = %v; want ErrAttachmentWriteFailed", err)
			}
			if disk.removed != "out/.attachment-1.tmp" {
				t.Fatalf("removed %q; want the temporary file", disk.removed)
			}
		})
	}
}

// TestWriteTargetFailsBeforeAnyTemporaryFile checks that a folder that cannot be made, and a temporary file that cannot
// be created, each fail the write with no rename.
func TestWriteTargetFailsBeforeAnyTemporaryFile(t *testing.T) {
	t.Parallel()

	disk := newAttachDisk()
	disk.mkdirErr = errors.New("not a folder")
	if _, err := disk.files().WriteTarget(context.Background(), "out/x.bin", nil); !errors.Is(err, contract.ErrAttachmentWriteFailed) || len(disk.calls) != 0 {
		t.Fatalf("folder error = %v, calls = %v; want a write failure before any temporary file", err, disk.calls)
	}

	disk = newAttachDisk()
	disk.tempErr = errors.New("no space")
	if _, err := disk.files().WriteTarget(context.Background(), "out/x.bin", nil); !errors.Is(err, contract.ErrAttachmentWriteFailed) || disk.renamed != "" {
		t.Fatalf("temp error = %v, renamed = %q; want a write failure and no rename", err, disk.renamed)
	}
}

// TestSizeReadsARegularFileOnly checks that an upload file's size is the size of a regular file, and that a folder or a
// missing file is unavailable.
func TestSizeReadsARegularFileOnly(t *testing.T) {
	t.Parallel()

	disk := newAttachDisk()
	disk.statInfo = attachInfo{mode: 0o644, size: 12}
	disk.statErr = nil
	if size, err := disk.files().Size("in/x.txt"); err != nil || size != 12 {
		t.Fatalf("Size = %d, %v; want 12", size, err)
	}

	disk = newAttachDisk()
	disk.statInfo = attachInfo{mode: fs.ModeDir | 0o755}
	disk.statErr = nil
	if _, err := disk.files().Size("in"); !errors.Is(err, contract.ErrLocalFileUnavailable) {
		t.Fatalf("folder: error = %v; want ErrLocalFileUnavailable", err)
	}

	disk = newAttachDisk()
	disk.statErr = fs.ErrNotExist
	if _, err := disk.files().Size("in/missing.txt"); !errors.Is(err, contract.ErrLocalFileUnavailable) {
		t.Fatalf("missing: error = %v; want ErrLocalFileUnavailable", err)
	}
}

// TestOpenReturnsTheFileOrItsUnavailableError checks that an open file is returned, and a file that will not open is
// unavailable.
func TestOpenReturnsTheFileOrItsUnavailableError(t *testing.T) {
	t.Parallel()

	rc, err := newAttachDisk().files().Open("in/x.txt")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = rc.Close() //nolint:errcheck // the test has read what it needs; a failed close is not the check

	d := newAttachDisk()
	d.openErr = os.ErrPermission
	if _, err := d.files().Open("in/x.txt"); !errors.Is(err, contract.ErrLocalFileUnavailable) {
		t.Fatalf("error = %v; want ErrLocalFileUnavailable", err)
	}
}

// TestNewAttachmentFilesWiresTheRealDisk checks that the constructor fills every call of the disk, so no step is left
// without its function. It touches no file.
func TestNewAttachmentFilesWiresTheRealDisk(t *testing.T) {
	t.Parallel()

	files := NewAttachmentFiles()
	if files.Lstat == nil || files.Stat == nil || files.OpenFile == nil || files.MkdirAll == nil ||
		files.CreateTemp == nil || files.Rename == nil || files.Remove == nil {
		t.Fatal("a disk call is missing")
	}
}
