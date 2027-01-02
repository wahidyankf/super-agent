package ports

import (
	"context"
	"io"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// AttachmentRequest is what an upload asks the wiki for: the document the attachment belongs to, its name, its content
// type, and its size in bytes.
type AttachmentRequest struct {
	DocumentID  string
	Name        string
	ContentType string
	Size        int64
}

// AttachmentTicket is the answer to an upload request: the ID of the new attachment, and the address and the form fields
// that the file is sent to.
type AttachmentTicket struct {
	ID        string
	UploadURL string
	Form      map[string]string
}

// AttachmentFile is the file one upload sends: its name, its content type, its size in bytes, and its bytes.
type AttachmentFile struct {
	Name        string
	ContentType string
	Size        int64
	Body        io.Reader
}

// AttachmentStore moves the bytes of the attachments of one source. CreateAttachment asks the wiki for an attachment and
// an address to send the file to. UploadAttachment sends the file once to that address. DownloadAttachment fetches the
// bytes of one attachment. None of them retries a request.
type AttachmentStore interface {
	CreateAttachment(ctx context.Context, req AttachmentRequest) (AttachmentTicket, error)
	UploadAttachment(ctx context.Context, ticket AttachmentTicket, file AttachmentFile) error
	DownloadAttachment(ctx context.Context, id contract.AttachmentID) ([]byte, error)
}

// AttachmentResolver returns the attachment store of one source. A source with no store returns
// contract.ErrUnsupportedSource.
type AttachmentResolver interface {
	Store(source contract.Source) (AttachmentStore, error)
}

// AttachmentFiles is the local disk of the attachment commands. CheckTarget changes nothing. WriteTarget replaces a
// regular file through a temporary file and a rename. Size and Open read the file that an upload sends.
type AttachmentFiles interface {
	// CheckTarget refuses a download path that is not one plain file name, or that names an existing folder or link.
	CheckTarget(path string) error
	// WriteTarget stores data at path and returns the path it wrote.
	WriteTarget(ctx context.Context, path string, data []byte) (string, error)
	// Size returns the size in bytes of the regular file at path.
	Size(path string) (int64, error)
	// Open opens the regular file at path for reading. The caller closes it.
	Open(path string) (io.ReadCloser, error)
}
