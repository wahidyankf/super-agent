package domain

import (
	"errors"
	"regexp"
)

// MaxAttachmentBytes is the largest file an attachment upload sends, and the largest a download keeps: 25 MiB. The check
// runs before any request, so a larger file is refused with no network call.
const MaxAttachmentBytes int64 = 25 << 20

// maxContentTypeLength bounds the content type that an upload names.
const maxContentTypeLength = 255

// contentTypePattern accepts one "type/subtype" with the token characters of RFC 6838.
var contentTypePattern = regexp.MustCompile(`^[A-Za-z0-9!#$&^_.+-]+/[A-Za-z0-9!#$&^_.+-]+$`)

// AttachmentID is an attachment identifier that passed validation. Build it with NewAttachmentID.
type AttachmentID struct {
	value string
}

// NewAttachmentID validates raw as a canonical UUID.
func NewAttachmentID(raw string) (AttachmentID, error) {
	if ValidateUUID(raw) != nil {
		return AttachmentID{}, ErrInvalidAttachmentID
	}
	return AttachmentID{value: raw}, nil
}

// String returns the validated identifier.
func (id AttachmentID) String() string {
	return id.value
}

// ValidateContentType accepts one type/subtype of at most 255 characters, such as text/plain.
func ValidateContentType(raw string) error {
	if len(raw) > maxContentTypeLength || !contentTypePattern.MatchString(raw) {
		return ErrInvalidContentType
	}
	return nil
}

// The attachment errors. Each text is fixed and names no value, a path, or a key.
var (
	// ErrInvalidAttachmentID reports an attachment ID that is not a canonical UUID.
	ErrInvalidAttachmentID = errors.New("invalid attachment ID")
	// ErrInvalidContentType reports a content type that is not one type/subtype.
	ErrInvalidContentType = errors.New("invalid content type: use type/subtype, such as text/plain")
	// ErrAttachmentTooLarge reports a file over the 25 MiB attachment limit. It is checked before any request.
	ErrAttachmentTooLarge = errors.New("the file is larger than the 25 MiB attachment limit")
	// ErrAttachmentURLRefused reports an address that Outline sent for an attachment and that the client does not use: not
	// HTTPS, with user information, or a private or loopback address that is not the source's own host.
	ErrAttachmentURLRefused = errors.New("the attachment address that Outline sent is not allowed")
	// ErrAttachmentRedirectRefused reports a download redirect that the client does not follow: a status other than 302, 303, or
	// 307 to another origin, and every redirect of the file request. A target that breaks the URL rules is refused first, as
	// ErrAttachmentURLRefused.
	ErrAttachmentRedirectRefused = errors.New("Outline redirected the attachment to another host, which is not followed") //nolint:staticcheck // ST1005: the text starts with the product name, and the CLI prints it as it is.
	// ErrAttachmentRedirectFailed reports that the file at the address that Outline redirected a download to could not be
	// read: a second redirect, a status that is not 2xx, or a file over the attachment limit. Its text names no address.
	ErrAttachmentRedirectFailed = errors.New("the attachment could not be read from the address that Outline redirected to")
	// ErrLocalPathRefused reports a download path that is not one plain file name, or that names a folder or a link.
	ErrLocalPathRefused = errors.New("the local path must name one plain file, not a folder or a link")
	// ErrLocalFileUnavailable reports an upload file that is missing or is not a regular file.
	ErrLocalFileUnavailable = errors.New("the file to upload is missing or is not a regular file")
	// ErrAttachmentWriteFailed reports that the downloaded bytes could not be stored at the local path.
	ErrAttachmentWriteFailed = errors.New("could not write the downloaded attachment")
	// ErrAttachmentUploadFailed reports a file send that failed after the attachment was created. The attachment exists, so
	// the caller checks the wiki before any retry.
	ErrAttachmentUploadFailed = errors.New("the file upload failed after the attachment was created; check the wiki before you retry")
)
