package behaviour

import (
	"bytes"
	"context"
	"io"
	"path"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// memAttachFiles is the attachment disk of the in-memory level. It keeps the files in the memory tree of the backend. A name
// that is not absolute is relative to the scenario folder, as the working directory is at the other levels.
type memAttachFiles struct {
	m *memoryBackend
}

// attachmentFiles returns the attachment disk of the in-memory level.
func (m *memoryBackend) attachmentFiles() ports.AttachmentFiles {
	return memAttachFiles{m: m}
}

// resolve returns the absolute path of one name.
func (f memAttachFiles) resolve(name string) string {
	if path.IsAbs(name) {
		return path.Clean(name)
	}
	return path.Join(memRoot, name)
}

// CheckTarget refuses a name that ends in a slash or that names a folder, and accepts any other name.
func (f memAttachFiles) CheckTarget(name string) error {
	if strings.HasSuffix(name, "/") || f.m.dirExists(f.resolve(name)) {
		return contract.ErrLocalPathRefused
	}
	return nil
}

// WriteTarget stores the bytes under the name, and replaces a file already there.
func (f memAttachFiles) WriteTarget(ctx context.Context, name string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := f.m.writeFile(f.resolve(name), data); err != nil {
		return "", contract.ErrAttachmentWriteFailed
	}
	return name, nil
}

// Size returns the length of the stored file, or ErrLocalFileUnavailable when none is stored under the name.
func (f memAttachFiles) Size(name string) (int64, error) {
	data, err := f.m.readFile(f.resolve(name))
	if err != nil {
		return 0, contract.ErrLocalFileUnavailable
	}
	return int64(len(data)), nil
}

// Open returns a reader of the stored file, or ErrLocalFileUnavailable when none is stored under the name.
func (f memAttachFiles) Open(name string) (io.ReadCloser, error) {
	data, err := f.m.readFile(f.resolve(name))
	if err != nil {
		return nil, contract.ErrLocalFileUnavailable
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}
