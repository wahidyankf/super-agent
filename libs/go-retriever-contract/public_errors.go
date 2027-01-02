package contract

// PublicErrors returns the sentinel errors whose fixed texts may reach a person or a model. Every inbound adapter
// shows these texts and no other. An error outside this list gets a generic text, because its raw text can carry
// upstream detail or a local path. A new sentinel that a caller may show is added here, once, for every adapter.
func PublicErrors() []error {
	return append([]error{
		ErrInvalidCollectionID,
		ErrInvalidDocumentID,
		ErrUnsupportedSource,
		ErrExportWriteFailed,
		ErrCollectionNotFound,
		ErrDocumentNotFound,
		ErrNotFound,
		ErrKeyRejected,
		ErrAccessDenied,
		ErrSourceRateLimited,
		ErrRetryAfterTooLong,
		ErrRedirected,
		ErrTimedOut,
		ErrHTTPSRequired,
		ErrCatalogMissing,
		ErrUnreachable,
		ErrUpstreamFailure,
		ErrUnexpectedResponse,
		ErrPageCapReached,
		ErrReplyTooLarge,
		ErrInvalidSourceID,
		ErrWrongSourceKind,
		ErrUnknownSourceKind,
		ErrInvalidTag,
		ErrTooManyTags,
		ErrInvalidLimit,
		ErrInvalidOffset,
		ErrInvalidQuery,
		ErrInvalidOutputFormat,
		ErrOperationUnavailable,
		ErrUnsupportedOperation,
		ErrBadRequest,
		ErrInvalidID,
		ErrInvalidUUID,
		ErrInvalidShareID,
		ErrInvalidName,
		ErrInvalidText,
		ErrStandardInputUnsupported,
		ErrInvalidInt,
		ErrInvalidBool,
		ErrInvalidEnum,
		ErrSameDocument,
		ErrInvalidIDList,
		ErrInvalidTime,
		ErrInvalidURL,
		ErrInvalidIndex,
		ErrInvalidColor,
		ErrInvalidIcon,
		ErrInvalidScore,
		ErrMissingArgument,
		ErrExactlyOneArgument,
		ErrUnknownArgument,
		ErrSourceRequired,
		ErrWrongOperationClass,
		ErrWriteOutcomeUnknown,
		ErrUnresolvedName,
		ErrDocumentConflict,
	}, publicErrorsTail()...)
}

// publicErrorsTail returns the last public sentinels, kept apart so that PublicErrors stays within the function length limit.
func publicErrorsTail() []error {
	return []error{
		ErrInvalidReason, ErrInvalidEmail, ErrReadOnly,
		ErrInvalidAttachmentID, ErrInvalidContentType, ErrAttachmentTooLarge, ErrAttachmentURLRefused,
		ErrAttachmentRedirectRefused, ErrAttachmentRedirectFailed, ErrLocalPathRefused, ErrLocalFileUnavailable, ErrAttachmentWriteFailed,
		ErrAttachmentUploadFailed,
	}
}
