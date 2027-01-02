package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/domain"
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
func formatFor(name string) domain.OutputFormat {
	if name == "json" {
		return domain.FormatJSON
	}
	return domain.FormatText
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
		ownText[domain.CatalogError](),
		ownText[setupError](),
		textOf(func(e *connectorError) string { return e.msg }),
		ownText[specFileError](),
		ownText[domain.MissingKeyError](),
		ownText[domain.InvalidIdentityError](),
		textOf(func(e domain.UnknownSourceError) string {
			return fmt.Sprintf("unknown source %q; run retriever sources list", e.ID)
		}),
		textOf(func(e domain.AmbiguousSourceError) string {
			return fmt.Sprintf("more than one %s source exists (%s); pass --source <id>", e.Kind, strings.Join(e.IDs, ", "))
		}),
		ownText[domain.OperationUnavailableError](),
		ownText[plugin.PinMismatchError](),
		ownText[plugin.ProtocolError](),
		ownText[plugin.StartError](),
		ownText[domain.NoSourceOfKindError](),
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
	if errors.Is(err, domain.ErrNoSourceOfKind) {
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
	kindErr, ok := errors.AsType[domain.KindError](err)
	if !ok {
		return "", false
	}
	return kindErr.PublicText()
}

// sentinelText gives the fixed text of a public sentinel of the domain.
func sentinelText(err error) (string, bool) {
	for _, typed := range domain.PublicErrors() {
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
	{domain.ErrInvalidCollectionID, "invalid_collection_id"},
	{domain.ErrInvalidDocumentID, "invalid_document_id"},
	{domain.ErrExportWriteFailed, "export_write_failed"},
	{domain.ErrInvalidAttachmentID, "invalid_attachment_id"},
	{domain.ErrInvalidContentType, "invalid_content_type"},
	{domain.ErrAttachmentTooLarge, "attachment_too_large"},
	{domain.ErrAttachmentURLRefused, "attachment_url_refused"},
	{domain.ErrAttachmentRedirectRefused, "attachment_redirect_refused"},
	{domain.ErrAttachmentRedirectFailed, "attachment_redirect_failed"},
	{domain.ErrLocalPathRefused, "local_path_refused"},
	{domain.ErrLocalFileUnavailable, "local_file_unavailable"},
	{domain.ErrAttachmentWriteFailed, "attachment_write_failed"},
	{domain.ErrAttachmentUploadFailed, "attachment_upload_failed"},
	{domain.ErrUnsupportedSource, "unsupported_source"},
	{domain.ErrCollectionNotFound, "collection_not_found"},
	{domain.ErrDocumentNotFound, "document_not_found"},
	{domain.ErrUnresolvedName, "unresolved_name"},
	{domain.ErrNotFound, "not_found"},
	{domain.ErrInvalidShareID, "invalid_share_id"},
	{domain.ErrExactlyOneArgument, "exactly_one_argument"},
	{domain.ErrKeyRejected, "key_rejected"},
	{domain.ErrAccessDenied, "access_denied"},
	{domain.ErrSourceRateLimited, "rate_limited"},
	{domain.ErrRetryAfterTooLong, "retry_after_too_long"},
	{domain.ErrRedirected, "redirected"},
	{domain.ErrTimedOut, "timed_out"},
	{domain.ErrHTTPSRequired, "https_required"},
	{domain.ErrUnreachable, "unreachable"},
	{domain.ErrUpstreamFailure, "upstream_failure"},
	{domain.ErrUnexpectedResponse, "unexpected_response"},
	{domain.ErrPageCapReached, "page_cap_reached"},
	{domain.ErrReplyTooLarge, "reply_too_large"},
	{domain.ErrInvalidSourceID, "invalid_source_id"},
	{domain.ErrWrongSourceKind, "wrong_source_kind"},
	{domain.ErrUnknownSourceKind, "unknown_source_kind"},
	{domain.ErrInvalidTag, "invalid_tag"},
	{domain.ErrTooManyTags, "too_many_tags"},
	{domain.ErrInvalidLimit, "invalid_limit"},
	{domain.ErrInvalidOffset, "invalid_offset"},
	{domain.ErrInvalidQuery, "invalid_query"},
	{domain.ErrInvalidOutputFormat, "invalid_output_format"},
	{domain.ErrOperationUnavailable, "operation_unavailable"},
	{domain.ErrUnsupportedOperation, "unsupported_operation"},
	{domain.ErrBadRequest, "bad_request"},
	{domain.ErrInvalidID, "invalid_id"},
	{domain.ErrInvalidUUID, "invalid_uuid"},
	{domain.ErrInvalidName, "invalid_name"},
	{domain.ErrInvalidText, "invalid_text"},
	{domain.ErrStandardInputUnsupported, "standard_input_unsupported"},
	{domain.ErrInvalidInt, "invalid_number"},
	{domain.ErrInvalidBool, "invalid_bool"},
	{domain.ErrInvalidEnum, "invalid_enum"},
	{domain.ErrSameDocument, "same_document"},
	{domain.ErrInvalidIDList, "invalid_id_list"},
	{domain.ErrInvalidTime, "invalid_time"},
	{domain.ErrInvalidURL, "invalid_url"},
	{domain.ErrInvalidIndex, "invalid_index"},
	{domain.ErrInvalidColor, "invalid_color"},
	{domain.ErrInvalidIcon, "invalid_icon"},
	{domain.ErrInvalidScore, "invalid_score"},
	{domain.ErrMissingArgument, "missing_argument"},
	{domain.ErrUnknownArgument, "unknown_argument"},
	{domain.ErrSourceRequired, "source_required"},
	{domain.ErrWrongOperationClass, "wrong_operation_class"},
	{domain.ErrWriteOutcomeUnknown, "write_outcome_unknown"},
	{domain.ErrReadOnly, "read_only"},
	{errConfirmRequired, "confirm_required"},
	{errConfirmMismatch, "confirm_mismatch"},
	{domain.ErrInvalidEmail, "invalid_email"},
	{domain.ErrInvalidReason, "invalid_reason"},
	{domain.ErrDocumentConflict, "document_conflict"},
	{errNotConfigured, "not_configured"},
	{domain.ErrCatalogMissing, "catalog_missing"},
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
		{isA[domain.MissingKeyError], "key_missing"},
		{isA[domain.InvalidIdentityError], "identity_invalid"},
		{isA[domain.UnknownSourceError], "unknown_source"},
		{isA[domain.AmbiguousSourceError], "ambiguous_source"},
		{isA[domain.OperationUnavailableError], "operation_unavailable"},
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
	if isA[domain.CatalogError](err) {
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
	if named, ok := errors.AsType[domain.KindError](err); ok {
		return named.Kind.String()
	}
	return area
}

// retryable reports whether a failure may succeed when it is tried again later: a rate limit, a timeout, or a network
// failure before any reply. The JSON error body carries the flag, so a script can wait and retry.
func retryable(err error) bool {
	return errors.Is(err, domain.ErrSourceRateLimited) || errors.Is(err, domain.ErrTimedOut) ||
		errors.Is(err, domain.ErrUnreachable)
}

// withKind names the source kind of an error from one command, so its text and its JSON code carry that kind. An Outline error is returned as it is, so every Outline text and code stays the same. An
// error that already names a kind keeps it.
func withKind(kind domain.SourceKind, err error) error {
	if err == nil || kind == domain.KindOutline {
		return err
	}
	if _, ok := errors.AsType[domain.KindError](err); ok {
		return err
	}
	return domain.KindError{Kind: kind, Err: err}
}
