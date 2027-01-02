package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// errNotConfigured reports a command whose collaborator the composition root did not supply.
var errNotConfigured = errors.New("retriever is not configured for this command")

// setupError is a setup error from the composition root. Its text is the root's own text about the local wiring, such as
// the working directory, so it is printed as it is and the user sees why the wiring is missing.
type setupError struct {
	err error
}

func (e setupError) Error() string { return e.err.Error() }

func (e setupError) Unwrap() error { return e.err }

// codedError is an error that names its own stable code, such as retriever.connector.spec_invalid. The CLI prints that
// code in place of the area's generic one.
type codedError interface {
	ErrorCode() string
}

// specFileError is the error of a connector spec file that the spec loader refuses. Its text names the file, the field,
// and the rule, never a value, so publicMessage shows it as it is.
type specFileError interface {
	error
	SpecFile() string
}

// usageError is a mistake in the command line that the CLI found itself, such as a --port value out of range. Its text is
// written by the CLI and names only the flag and the value the user typed, so publicMessage shows it as it is.
type usageError struct {
	msg string
}

func (e usageError) Error() string { return e.msg }

// formatFor returns the output format a --output value names. Run refuses any value other than text or json before a
// command runs, so an empty value reads as text.
func formatFor(name string) contract.OutputFormat {
	if name == "json" {
		return contract.FormatJSON
	}
	return contract.FormatText
}

// writeJSON writes one JSON document, followed by a newline, to w.
func writeJSON(w io.Writer, v any) error {
	return json.NewEncoder(w).Encode(v) //nolint:wrapcheck // a failed write goes back as it is; Run's pipe check reads it.
}

// publicMessage maps a use-case error onto text that is safe to print. Only fixed texts reach the terminal, plus the
// texts of the typed errors that name a source or a setting and carry no secret. Any other error gets a generic text,
// because its raw text can carry upstream detail or a local path. The first rule that matches gives the text.
func publicMessage(err error) string {
	for _, rule := range messageRules() {
		if text, ok := rule(err); ok {
			return text
		}
	}
	return "unexpected error"
}

// messageRule returns the public text of an error it recognises, and false for any other error.
type messageRule func(err error) (string, bool)

// messageRules returns the rules of publicMessage in the order they are tried. A plugin failure keeps its fixed text
// in every command that reports it: the text names the rule and never a value, because a frame may echo a secret. The
// timeout unwraps to the bounded wait the sentinel rules name.
func messageRules() []messageRule {
	return []messageRule{
		textOf(func(e usageError) string { return e.msg }),
		ownText[refusedError](),
		ownText[contract.CatalogError](),
		ownText[setupError](),
		textOf(func(e *connectorError) string { return e.msg }),
		ownText[specFileError](),
		ownText[contract.MissingKeyError](),
		ownText[contract.InvalidIdentityError](),
		textOf(func(e contract.UnknownSourceError) string {
			return fmt.Sprintf("unknown source %q; run retriever sources list", e.ID)
		}),
		textOf(func(e contract.AmbiguousSourceError) string {
			return fmt.Sprintf("more than one %s source exists (%s); pass --source <id>", e.Kind, strings.Join(e.IDs, ", "))
		}),
		ownText[contract.OperationUnavailableError](),
		ownText[plugin.PinMismatchError](),
		ownText[plugin.ProtocolError](),
		ownText[plugin.StartError](),
		ownText[contract.NoSourceOfKindError](),
		confirmText,
		rawNoSourceText,
		notConfiguredText,
		kindPublicText,
		sentinelText,
	}
}

// textOf returns the rule that matches an error of type E and gives the text that text builds from it.
func textOf[E error](text func(E) string) messageRule {
	return func(err error) (string, bool) {
		typed, ok := errors.AsType[E](err)
		if !ok {
			return "", false
		}
		return text(typed), true
	}
}

// ownText returns the rule that matches an error of type E and gives that error's own text.
func ownText[E error]() messageRule {
	return textOf(func(e E) string { return e.Error() })
}

// rawNoSourceText gives the default kind's text to the raw no-source sentinel, which names no kind.
func rawNoSourceText(err error) (string, bool) {
	if errors.Is(err, contract.ErrNoSourceOfKind) {
		return "no outline source is configured", true
	}
	return "", false
}

// notConfiguredText gives the text of a command the wiring does not serve.
func notConfiguredText(err error) (string, bool) {
	if errors.Is(err, errNotConfigured) {
		return err.Error(), true
	}
	return "", false
}

// kindPublicText gives the public text of a kind-named error, when its kind has one.
func kindPublicText(err error) (string, bool) {
	kindErr, ok := errors.AsType[contract.KindError](err)
	if !ok {
		return "", false
	}
	return kindErr.PublicText()
}

// sentinelText gives the fixed text of a public sentinel of the domain.
func sentinelText(err error) (string, bool) {
	for _, typed := range contract.PublicErrors() {
		if errors.Is(err, typed) {
			return typed.Error(), true
		}
	}
	return "", false
}

// errorReasons maps every public sentinel onto the reason of its JSON error code. Each entry has its own code, and a test
// checks that the codes are distinct and that none is the generic code.
//
//nolint:gochecknoglobals // a read-only table that the tests range over to check every code.
var errorReasons = []struct {
	err    error
	reason string
}{
	{contract.ErrInvalidCollectionID, "invalid_collection_id"},
	{contract.ErrInvalidDocumentID, "invalid_document_id"},
	{contract.ErrExportWriteFailed, "export_write_failed"},
	{contract.ErrInvalidAttachmentID, "invalid_attachment_id"},
	{contract.ErrInvalidContentType, "invalid_content_type"},
	{contract.ErrAttachmentTooLarge, "attachment_too_large"},
	{contract.ErrAttachmentURLRefused, "attachment_url_refused"},
	{contract.ErrAttachmentRedirectRefused, "attachment_redirect_refused"},
	{contract.ErrAttachmentRedirectFailed, "attachment_redirect_failed"},
	{contract.ErrLocalPathRefused, "local_path_refused"},
	{contract.ErrLocalFileUnavailable, "local_file_unavailable"},
	{contract.ErrAttachmentWriteFailed, "attachment_write_failed"},
	{contract.ErrAttachmentUploadFailed, "attachment_upload_failed"},
	{contract.ErrUnsupportedSource, "unsupported_source"},
	{contract.ErrCollectionNotFound, "collection_not_found"},
	{contract.ErrDocumentNotFound, "document_not_found"},
	{contract.ErrUnresolvedName, "unresolved_name"},
	{contract.ErrNotFound, "not_found"},
	{contract.ErrInvalidShareID, "invalid_share_id"},
	{contract.ErrExactlyOneArgument, "exactly_one_argument"},
	{contract.ErrKeyRejected, "key_rejected"},
	{contract.ErrAccessDenied, "access_denied"},
	{contract.ErrSourceRateLimited, "rate_limited"},
	{contract.ErrRetryAfterTooLong, "retry_after_too_long"},
	{contract.ErrRedirected, "redirected"},
	{contract.ErrTimedOut, "timed_out"},
	{contract.ErrHTTPSRequired, "https_required"},
	{contract.ErrUnreachable, "unreachable"},
	{contract.ErrUpstreamFailure, "upstream_failure"},
	{contract.ErrUnexpectedResponse, "unexpected_response"},
	{contract.ErrPageCapReached, "page_cap_reached"},
	{contract.ErrReplyTooLarge, "reply_too_large"},
	{contract.ErrInvalidSourceID, "invalid_source_id"},
	{contract.ErrWrongSourceKind, "wrong_source_kind"},
	{contract.ErrUnknownSourceKind, "unknown_source_kind"},
	{contract.ErrInvalidTag, "invalid_tag"},
	{contract.ErrTooManyTags, "too_many_tags"},
	{contract.ErrInvalidLimit, "invalid_limit"},
	{contract.ErrInvalidOffset, "invalid_offset"},
	{contract.ErrInvalidQuery, "invalid_query"},
	{contract.ErrInvalidOutputFormat, "invalid_output_format"},
	{contract.ErrOperationUnavailable, "operation_unavailable"},
	{contract.ErrUnsupportedOperation, "unsupported_operation"},
	{contract.ErrBadRequest, "bad_request"},
	{contract.ErrInvalidID, "invalid_id"},
	{contract.ErrInvalidUUID, "invalid_uuid"},
	{contract.ErrInvalidName, "invalid_name"},
	{contract.ErrInvalidText, "invalid_text"},
	{contract.ErrStandardInputUnsupported, "standard_input_unsupported"},
	{contract.ErrInvalidInt, "invalid_number"},
	{contract.ErrInvalidBool, "invalid_bool"},
	{contract.ErrInvalidEnum, "invalid_enum"},
	{contract.ErrSameDocument, "same_document"},
	{contract.ErrInvalidIDList, "invalid_id_list"},
	{contract.ErrInvalidTime, "invalid_time"},
	{contract.ErrInvalidURL, "invalid_url"},
	{contract.ErrInvalidIndex, "invalid_index"},
	{contract.ErrInvalidColor, "invalid_color"},
	{contract.ErrInvalidIcon, "invalid_icon"},
	{contract.ErrInvalidScore, "invalid_score"},
	{contract.ErrMissingArgument, "missing_argument"},
	{contract.ErrUnknownArgument, "unknown_argument"},
	{contract.ErrSourceRequired, "source_required"},
	{contract.ErrWrongOperationClass, "wrong_operation_class"},
	{contract.ErrWriteOutcomeUnknown, "write_outcome_unknown"},
	{contract.ErrReadOnly, "read_only"},
	{errConfirmRequired, "confirm_required"},
	{errConfirmMismatch, "confirm_mismatch"},
	{contract.ErrInvalidEmail, "invalid_email"},
	{contract.ErrInvalidReason, "invalid_reason"},
	{contract.ErrDocumentConflict, "document_conflict"},
	{errNotConfigured, "not_configured"},
	{contract.ErrCatalogMissing, "catalog_missing"},
}

// errorCode returns the code of a failed command: retriever.<area>.<reason>. The area is the source kind of a kind-named
// error, and otherwise the area of the command. A code names the failure, never a value. The generic
// code is used only for an error that no entry names. An error that carries its own stable code, such as a refused connector
// spec, keeps that code in every command that reports it.
func errorCode(err error, area string) string {
	var coded codedError
	if errors.As(err, &coded) {
		return coded.ErrorCode()
	}
	return "retriever." + areaFor(err, area) + "." + reasonOf(err)
}

// reasonOf returns the reason part of an error's code: the reason of its type, then of its public sentinel, then of a
// catalog error, and otherwise the generic reason.
func reasonOf(err error) string {
	typed := []struct {
		is     func(error) bool
		reason string
	}{
		{isA[usageError], "usage_invalid_argument"},
		{isA[refusedError], "refused"},
		{isA[contract.MissingKeyError], "key_missing"},
		{isA[contract.InvalidIdentityError], "identity_invalid"},
		{isA[contract.UnknownSourceError], "unknown_source"},
		{isA[contract.AmbiguousSourceError], "ambiguous_source"},
		{isA[contract.OperationUnavailableError], "operation_unavailable"},
	}
	for _, rule := range typed {
		if rule.is(err) {
			return rule.reason
		}
	}
	for _, e := range errorReasons {
		if errors.Is(err, e.err) {
			return e.reason
		}
	}
	if isA[contract.CatalogError](err) {
		return "catalog_invalid"
	}
	return "failed"
}

// isA reports whether err, or an error it wraps, is of type E.
func isA[E error](err error) bool {
	_, ok := errors.AsType[E](err)
	return ok
}

// areaFor returns the namespace of an error's code: the kind of a kind-named error, or the command's area.
func areaFor(err error, area string) string {
	if named, ok := errors.AsType[contract.KindError](err); ok {
		return named.Kind.String()
	}
	return area
}

// retryable reports whether a failure may succeed when it is tried again later: a rate limit, a timeout, or a network
// failure before any reply. The JSON error body carries the flag, so a script can wait and retry.
func retryable(err error) bool {
	return errors.Is(err, contract.ErrSourceRateLimited) || errors.Is(err, contract.ErrTimedOut) ||
		errors.Is(err, contract.ErrUnreachable)
}

// withKind names the source kind of an error from one command, so its text and its JSON code carry that kind. An Outline error is returned as it is, so every Outline text and code stays the same. An
// error that already names a kind keeps it.
func withKind(kind contract.SourceKind, err error) error {
	if err == nil || kind == contract.KindOutline {
		return err
	}
	if _, ok := errors.AsType[contract.KindError](err); ok {
		return err
	}
	return contract.KindError{Kind: kind, Err: err}
}
