package sources

import (
	"context"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// UploadInput is one upload: the local file, the document it joins, and the name and content type the file is sent
// under. The CLI chooses the defaults, so the use case sees the final values.
type UploadInput struct {
	Path        string
	DocumentID  string
	Name        string
	ContentType string
}

// UploadPlan is a prepared upload: the source it would run against, and the size of the file it would send. Nothing has
// been sent when a plan exists.
type UploadPlan struct {
	Source string
	Size   int64
}

// DownloadAttachment fetches one attachment of the selected outline source and writes its bytes to out. The order is
// fixed: the local path is checked first, then the attachment ID, then the source is selected, and only then the store is
// asked for the bytes. A refused path or ID makes no request. The file is written only after the download succeeds, and
// the path the disk reports is returned.
func DownloadAttachment(
	ctx context.Context,
	svc Service,
	files ports.AttachmentFiles,
	source *string,
	attachmentID string,
	out string,
) (string, error) {
	if err := files.CheckTarget(out); err != nil {
		return "", err
	}
	parsed, err := contract.NewAttachmentID(attachmentID)
	if err != nil {
		return "", err
	}
	src, err := selectSource(svc, contract.KindOutline, source)
	if err != nil {
		return "", err
	}
	store, err := attachmentStoreOf(svc, src)
	if err != nil {
		return "", err
	}
	data, err := store.DownloadAttachment(ctx, parsed)
	if err != nil {
		return "", err
	}
	return files.WriteTarget(ctx, out, data)
}

// UploadFile sends one local file as an attachment of a document of the named outline source. A read-only service refuses
// it first, before any lookup. The rest of the checks run in the order PlanUpload documents, and the file is opened only
// after them. The attachment is created first, and then the file is sent once. A failed create sends no file, and the
// caller never retries a send.
func UploadFile(
	ctx context.Context,
	svc Service,
	files ports.AttachmentFiles,
	source *string,
	upload UploadInput,
) (ports.AttachmentTicket, error) {
	if svc.ReadOnly {
		return ports.AttachmentTicket{}, contract.ErrReadOnly
	}
	prep, err := prepareUpload(svc, files, source, upload)
	if err != nil {
		return ports.AttachmentTicket{}, err
	}
	body, err := files.Open(upload.Path)
	if err != nil {
		return ports.AttachmentTicket{}, err
	}
	defer func() { _ = body.Close() }() //nolint:errcheck // the bytes are sent or refused already; a close failure changes nothing
	ticket, err := prep.store.CreateAttachment(ctx, prep.request(upload))
	if err != nil {
		return ports.AttachmentTicket{}, err
	}
	file := ports.AttachmentFile{Name: upload.Name, ContentType: upload.ContentType, Size: prep.size, Body: body}
	if err := prep.store.UploadAttachment(ctx, ticket, file); err != nil {
		return ports.AttachmentTicket{}, err
	}
	return ticket, nil
}

// PlanUpload prepares one upload without sending it. It takes the checks of UploadFile in the same order and refuses the
// same inputs with the same errors, except that read-only mode does not refuse a plan, because a plan changes nothing. The
// file is only stat-ed, never opened.
func PlanUpload(svc Service, files ports.AttachmentFiles, source *string, upload UploadInput) (UploadPlan, error) {
	prep, err := prepareUpload(svc, files, source, upload)
	if err != nil {
		return UploadPlan{}, err
	}
	return UploadPlan{Source: prep.src.ID().String(), Size: prep.size}, nil
}

// uploadPrep is an upload that has passed every check before the file is opened: its store, its source, its document, and
// its size.
type uploadPrep struct {
	store ports.AttachmentStore
	src   contract.Source
	size  int64
}

// request returns the create request of the prepared upload.
func (p uploadPrep) request(upload UploadInput) ports.AttachmentRequest {
	return ports.AttachmentRequest{DocumentID: upload.DocumentID, Name: upload.Name, ContentType: upload.ContentType, Size: p.size}
}

// prepareUpload runs the checks of an upload that come before the file is opened: the document ID, the name, and the
// content type; the source, which a change must name; the file's size, which must be a regular file of at most the
// attachment limit; and the store of the source.
func prepareUpload(svc Service, files ports.AttachmentFiles, source *string, upload UploadInput) (uploadPrep, error) {
	if err := contract.ValidateUUID(upload.DocumentID); err != nil {
		return uploadPrep{}, contract.ErrInvalidDocumentID
	}
	if err := contract.ValidateName(upload.Name); err != nil {
		return uploadPrep{}, err
	}
	if err := contract.ValidateContentType(upload.ContentType); err != nil {
		return uploadPrep{}, err
	}
	if source == nil {
		return uploadPrep{}, contract.ErrSourceRequired
	}
	src, err := selectSource(svc, contract.KindOutline, source)
	if err != nil {
		return uploadPrep{}, err
	}
	size, err := files.Size(upload.Path)
	if err != nil {
		return uploadPrep{}, err
	}
	if size > contract.MaxAttachmentBytes {
		return uploadPrep{}, contract.ErrAttachmentTooLarge
	}
	store, err := attachmentStoreOf(svc, src)
	if err != nil {
		return uploadPrep{}, err
	}
	return uploadPrep{store: store, src: src, size: size}, nil
}

// attachmentStoreOf returns the attachment store of a selected source. A service with no resolver, or a source with no
// store, is ErrUnsupportedSource.
func attachmentStoreOf(svc Service, src contract.Source) (ports.AttachmentStore, error) {
	if svc.Attachments == nil {
		return nil, contract.ErrUnsupportedSource
	}
	return svc.Attachments.Store(src)
}
