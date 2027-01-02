package engine

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// reply is the part of one exchange that the classifier reads: the status, the Retry-After value, and the body of a
// successful reply. The body of any other reply is never read, except the 404 body of an operation that declares an
// unavailable message, which the classifier compares for exact equality only, so it never reaches an error.
type reply struct {
	status     int
	retryAfter string
	body       []byte
}

// send runs one request of an operation until it gets a reply it can use. A rate limit is retried after its wait, at
// most maxRetries times, for a read and for a write alike, because a 429 reply says the source refused the request before
// it acted. Every other failure stops at once. For a write, a failure after the request left is an unknown outcome, and
// the write is not sent again.
func (e *Engine) send(ctx context.Context, o spec.Operation, r request) (any, error) {
	root, _, err := e.sendFull(ctx, o, r)
	return root, err
}

// sendFull runs one request of an operation until it gets a reply it can use, and returns the decoded reply with the
// status of the last reply it received, or zero when no reply arrived. A fallback reads the status to decide whether
// its trigger fired; every other caller reads only the reply. The retries, the waits, and the closed errors are the
// same as send, because it is send: every request of a fallback runs under every safeguard of the engine.

// retryWait returns the wait before a rate-limited request is sent again. Every read paces its requests like the Go
// gateway it replaces, so a wait shorter than the pacing delay is topped up to it; a longer Retry-After already
// covers the delay. Kiwi E17 reuses this pacing for its own reads.
func retryWait(wait time.Duration) time.Duration {
	if wait < pageAllMinDelay {
		return pageAllMinDelay
	}
	return wait
}

// unavailableMethod reports whether a 404 reply proves the method is missing: the operation declares the exact body
// message, and the body carries it in its message field. The match is equality with the declared constant only, and
// the message never reaches an error: the failure names the method, never the body. A 404 with any other body falls
// through to the mapped reason, so a missing object keeps its own failure.
func unavailableMethod(operation spec.Operation, rep reply) bool {
	if rep.status != http.StatusNotFound || operation.Response.UnavailableMessage == "" {
		return false
	}
	var body struct {
		Message string `json:"message"`
	}
	return json.Unmarshal(rep.body, &body) == nil && body.Message == operation.Response.UnavailableMessage
}

func (e *Engine) sendFull(ctx context.Context, operation spec.Operation, r request) (any, int, error) {
	write := operation.Access != accessRead
	for attempt := 0; ; attempt++ {
		rep, err := e.exchange(ctx, operation, r, write)
		if err != nil {
			return nil, 0, err
		}
		if unavailableMethod(operation, rep) {
			return nil, rep.status, contract.OperationUnavailableError{Method: operation.Method}
		}
		wait, retry, err := classify(operation, rep.status, rep.retryAfter)
		if retry {
			if waitErr := e.awaitRetry(ctx, attempt, wait); waitErr != nil {
				return nil, rep.status, waitErr
			}
			continue
		}
		if err != nil {
			return nil, rep.status, failedReplyError(err, write, rep.status)
		}
		root, err := decodeReplyFor(operation, rep.body)
		if err != nil && write {
			return nil, rep.status, contract.ErrWriteOutcomeUnknown
		}
		return root, rep.status, err
	}
}

// awaitRetry waits the retry delay of a rate limit. Once the retries are spent, it fails as rate limited instead.
func (e *Engine) awaitRetry(ctx context.Context, attempt int, wait time.Duration) error {
	if attempt >= maxRetries {
		return contract.ErrSourceRateLimited
	}
	return e.ports.Clock.Sleep(ctx, retryWait(wait))
}

// failedReplyError returns the error of a failed reply. A write whose reply cannot tell what the source did has an
// unknown outcome.
func failedReplyError(err error, write bool, status int) error {
	if write && unusableWriteReply(status) {
		return contract.ErrWriteOutcomeUnknown
	}
	return err
}

// exchange sends one request once. It reads the key for this request, sets the authorization header, and runs the
// request under the time limit. The body of a successful reply is read up to the reply cap, and a longer one fails. For a
// write, the reply is read whole, up to the cap, whatever its status, and a failure after the request left is an unknown
// outcome. A connection that never opened means the request did not leave, so that failure is known. The 404 body of
// an operation that declares an unavailable message is read too, up to the cap, so the classifier can compare its
// exact message; every other failed reply keeps no body.
func (e *Engine) exchange(ctx context.Context, operation spec.Operation, outgoing request, write bool) (reply, error) {
	key, err := e.ports.Credentials.APIKey(e.src.Credential())
	if err != nil {
		return reply{}, err
	}
	secret := key.Reveal()
	tctx, cancel := e.ports.Clock.WithTimeout(ctx, e.timeout)
	defer cancel()
	var connected atomic.Bool
	trace := &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	}
	req, err := e.newRequest(httptrace.WithClientTrace(tctx, trace), outgoing, key)
	if err != nil {
		return reply{}, err
	}
	resp, err := e.client.Do(req)
	if err != nil {
		// An injected transport stands for the network, so its failure follows the request. The guarded transport
		// has made a connection only once the trace reports one.
		if write && (connected.Load() || e.ports.Transport != nil) {
			return reply{}, contract.ErrWriteOutcomeUnknown
		}
		return reply{}, transportError(ctx, err, secret)
	}
	defer resp.Body.Close() //nolint:errcheck // the reply is read before the close, so a close fault changes nothing
	return e.readReply(ctx, operation, resp, write, secret)
}

// newRequest builds the request of one exchange: the method, the target on the base of the source, the body, the
// fixed headers, and the key.
func (e *Engine) newRequest(ctx context.Context, outgoing request, key contract.ApiKey) (*http.Request, error) {
	var body io.Reader
	if outgoing.body != nil {
		body = bytes.NewReader(outgoing.body)
	}
	req, err := http.NewRequestWithContext(ctx, outgoing.method, e.base+outgoing.target, body)
	if err != nil {
		return nil, fmt.Errorf("the request could not be built: %w", err)
	}
	req.Header = http.Header{}
	maps.Copy(req.Header, outgoing.header)
	req.Header.Set("Accept", "application/json")
	if outgoing.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authErr := e.authenticate(req, key); authErr != nil {
		return nil, authErr
	}
	return req, nil
}

// readReply reads the reply of one exchange. A write reads its whole reply, up to the cap, whatever its status, and a
// failed read is an unknown outcome. A failed read reply goes to readFailedReply. A good read reply is read whole, up
// to the cap.
func (e *Engine) readReply(ctx context.Context, operation spec.Operation, resp *http.Response, write bool, secret string) (reply, error) {
	rep := reply{status: resp.StatusCode, retryAfter: resp.Header.Get("Retry-After"), body: nil}
	switch {
	case write:
		raw, err := readCapped(resp.Body, e.maxReply)
		if err != nil {
			return reply{}, contract.ErrWriteOutcomeUnknown
		}
		rep.body = raw
		return rep, nil
	case rep.status < 200 || rep.status >= 300:
		return e.readFailedReply(ctx, operation, resp.Body, rep, secret)
	}
	raw, err := readCapped(resp.Body, e.maxReply)
	if errors.Is(err, contract.ErrReplyTooLarge) {
		return reply{}, err
	}
	if err != nil {
		return reply{}, transportError(ctx, err, secret)
	}
	rep.body = raw
	return rep, nil
}

// readFailedReply keeps no body of a failed reply, except the 404 of an operation that declares an unavailable
// message, which is read up to the cap so the classifier can compare its exact message.
func (e *Engine) readFailedReply(ctx context.Context, operation spec.Operation, body io.Reader, rep reply, secret string) (reply, error) {
	if rep.status != http.StatusNotFound || operation.Response.UnavailableMessage == "" {
		return rep, nil
	}
	raw, err := readCapped(body, e.maxReply)
	if err != nil {
		return reply{}, transportError(ctx, err, secret)
	}
	rep.body = raw
	return rep, nil
}

// authenticate sets the key on a request in the form the spec names. The key goes only in the one header that the auth
// type uses, and a basic identity is read from its own port.
func (e *Engine) authenticate(req *http.Request, key contract.ApiKey) error {
	secret := key.Reveal()
	switch e.model.Auth.Type {
	case "basic":
		id, err := e.ports.Identities.Identity(e.src.Identity())
		if err != nil {
			return err
		}
		pair := id.Reveal() + ":" + secret
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(pair)))
	case "header":
		req.Header.Set(e.model.Auth.HeaderName, secret)
	default:
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	return nil
}

// readCapped reads at most limit bytes. A reply one byte longer than the limit fails with ErrReplyTooLarge.
func readCapped(r io.Reader, limit int) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err //nolint:wrapcheck // the callers map it with errors.Is and redact its text
	}
	if len(raw) > limit {
		return nil, contract.ErrReplyTooLarge
	}
	return raw, nil
}

// classify maps the status of a reply to its outcome. It returns the wait and true when the read should retry after
// the wait, a nil error for a success, and otherwise the closed error of the reply. A redirect is refused before the
// spec's own mapping, and a rate limit is handled before it too.
func classify(operation spec.Operation, status int, retryAfter string) (time.Duration, bool, error) {
	switch {
	case status >= 300 && status < 400:
		return 0, false, contract.ErrRedirected
	case status == http.StatusTooManyRequests:
		return rateLimitWait(retryAfter)
	case status >= 200 && status < 300:
		return 0, false, nil
	}
	if reason, ok := operation.Response.Errors[strconv.Itoa(status)]; ok {
		return 0, false, reasonError(reason, operation.Method)
	}
	return 0, false, statusError(status)
}

// rateLimitWait reads the Retry-After header of a rate-limited reply. A header that does not parse fails as rate
// limited, and a wait over the cap fails as too long; any other wait is retried.
func rateLimitWait(retryAfter string) (time.Duration, bool, error) {
	seconds, ok := parseRetryAfter(retryAfter)
	if !ok {
		return 0, false, contract.ErrSourceRateLimited
	}
	if seconds > maxRetryAfter {
		return 0, false, contract.ErrRetryAfterTooLong
	}
	return time.Duration(seconds) * time.Second, true, nil
}

// statusError maps a failed status that the spec does not name to its error.
func statusError(status int) error {
	switch {
	case status == http.StatusUnauthorized:
		return contract.ErrKeyRejected
	case status == http.StatusForbidden:
		return contract.ErrAccessDenied
	case status == http.StatusBadRequest:
		return contract.ErrBadRequest
	case status == http.StatusNotFound:
		return contract.ErrNotFound
	case status >= 500 && status < 600:
		return contract.ErrUpstreamFailure
	}
	return contract.ErrUnexpectedResponse
}

// reasonError returns the closed error that a spec names for a status. A reason the engine does not know is an
// unexpected response, so a spec can never invent an outcome.
func reasonError(reason, method string) error {
	switch reason {
	case "key_rejected":
		return contract.ErrKeyRejected
	case "access_denied":
		return contract.ErrAccessDenied
	case "rate_limited":
		return contract.ErrSourceRateLimited
	case "not_found":
		return contract.ErrNotFound
	case "document_conflict":
		return contract.ErrDocumentConflict
	case "upstream_failure":
		return contract.ErrUpstreamFailure
	case "operation_unavailable":
		return contract.OperationUnavailableError{Method: method}
	case "unresolved_name":
		return contract.ErrUnresolvedName
	default:
		return contract.ErrUnexpectedResponse
	}
}

// parseRetryAfter reads a Retry-After value as a count of whole seconds. A value that is not digits is not usable. A
// value too large to count is returned one past the limit, so it is refused as too long.
func parseRetryAfter(value string) (int, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, false
	}
	for _, c := range trimmed {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return maxRetryAfter + 1, true
	}
	return n, true
}

// transportError maps a failed exchange to its error. A deadline is a timeout. A refused network keeps its own error.
// A cancelled caller keeps its own error. Any other failure is unreachable, and its text has the key redacted.
func transportError(ctx context.Context, err error, secret string) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return contract.ErrTimedOut
	case errors.Is(err, ErrNetworkRefused):
		return err
	case ctx.Err() != nil:
		return ctx.Err() //nolint:wrapcheck // the caller's own cancellation is returned as it is
	default:
		return fmt.Errorf("%w: %s", contract.ErrUnreachable, redact(err.Error(), secret))
	}
}

// redact replaces every occurrence of the secret in a text. An empty secret changes nothing.
func redact(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[REDACTED]")
}
