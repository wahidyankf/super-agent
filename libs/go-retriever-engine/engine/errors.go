package engine

import (
	"context"
	"errors"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// ErrNetworkRefused reports a source address that the engine never dials: an IP literal, a local name, or an address
// of a private, loopback, or link-local range, unless the catalog allows it. Its code is in the connector area, as ADR
// 001 names it, because the refusal belongs to the connector rules and not to one source kind.
var ErrNetworkRefused = errors.New("the source address is refused: an IP literal, a local name, or a private address")

// ErrInvalidHeader reports a header value that holds a control character or is not UTF-8. It is refused before any
// request leaves, so a value can never add a header line.
var ErrInvalidHeader = errors.New("a header value holds a control character or is not UTF-8")

// ErrBodyLimit reports the body of a POST read that is over 64 KiB or nests over 8 levels once it is rendered. It is refused
// before any request is sent, so no body that the limit forbids leaves.
var ErrBodyLimit = errors.New("the rendered body of the POST read is over 64 KiB or nests over 8 levels")

// ErrNotConfigured reports an engine that is built without a port or a setting that it needs to run.
var ErrNotConfigured = errors.New("the engine is missing a port or a setting that it needs")

// The exit statuses of a failed read, which the command line returns as its exit code. A timeout and a rate limit that
// is not waited out exit 124, as the ADR's exit contract says; every other failure exits 2.
const (
	// ExitFailed is the status of a read that did not complete.
	ExitFailed = 2
	// ExitTimedOut is the status of a read that timed out, or that a rate limit kept from completing.
	ExitTimedOut = 124
)

// errorReason pairs a sentinel error with the reason of its stable code.
type errorReason struct {
	err    error
	reason string
}

// reasons maps each sentinel the engine can return to the reason of its stable code. The reason names match the
// command line, so one error has one code on every surface.
func reasons() []errorReason {
	return []errorReason{
		{contract.ErrTimedOut, "timed_out"},
		{context.DeadlineExceeded, "timed_out"},
		{contract.ErrRedirected, "redirected"},
		{contract.ErrReplyTooLarge, "reply_too_large"},
		{contract.ErrUnexpectedResponse, "unexpected_response"},
		{ErrInvalidHeader, "invalid_header"},
		{ErrBodyLimit, "body_limit"},
		{ErrNotConfigured, "not_configured"},
		{contract.ErrKeyRejected, "key_rejected"},
		{contract.ErrAccessDenied, "access_denied"},
		{contract.ErrSourceRateLimited, "rate_limited"},
		{contract.ErrRetryAfterTooLong, "retry_after_too_long"},
		{contract.ErrNotFound, "not_found"},
		{contract.ErrBadRequest, "bad_request"},
		{contract.ErrUpstreamFailure, "upstream_failure"},
		{contract.ErrUnreachable, "unreachable"},
		{contract.ErrDocumentConflict, "document_conflict"},
		{contract.ErrUnresolvedName, "unresolved_name"},
		{contract.ErrWriteOutcomeUnknown, "write_outcome_unknown"},
		{contract.ErrOperationUnavailable, "operation_unavailable"},
		{contract.ErrUnsupportedOperation, "unsupported_operation"},
		{contract.ErrWrongOperationClass, "wrong_operation_class"},
		{contract.ErrWrongSourceKind, "wrong_source_kind"},
		{contract.ErrInvalidEndpoint, "invalid_endpoint"},
		{contract.ErrInvalidID, "invalid_id"},
		{contract.ErrInvalidDocumentID, "invalid_document_id"},
		{contract.ErrInvalidLimit, "invalid_limit"},
		{contract.ErrInvalidOffset, "invalid_offset"},
		{contract.ErrInvalidInt, "invalid_number"},
		{contract.ErrInvalidText, "invalid_text"},
		{contract.ErrInvalidName, "invalid_name"},
		{contract.ErrMissingArgument, "missing_argument"},
		{contract.ErrUnknownArgument, "unknown_argument"},
	}
}

// Code returns the stable code of a failed read: retriever.<area>.<reason>. The area is the source kind, except for a
// refused network, whose area is the connector. A code names the failure, never a value of the request.
func Code(kind string, err error) string {
	if errors.Is(err, ErrNetworkRefused) {
		return "retriever.connector.network_refused"
	}
	for _, r := range reasons() {
		if errors.Is(err, r.err) {
			return "retriever." + kind + "." + r.reason
		}
	}
	return "retriever." + kind + ".failed"
}

// ExitStatus returns the exit status of a failed read. A nil error exits 0.
func ExitStatus(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, contract.ErrTimedOut) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, contract.ErrSourceRateLimited) {
		return ExitTimedOut
	}
	return ExitFailed
}
