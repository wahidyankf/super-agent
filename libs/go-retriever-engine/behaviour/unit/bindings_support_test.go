package unit_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine/replay"
)

// The support of the unit bindings: the spec builders and the doubles. The doubles are in memory: no clock, file,
// environment, socket, or process is read.

const (
	// rebindKind is the example kind of every spec the bindings build.
	rebindKind = "example-wiki"
	// rebindCredential is the example variable that names the key.
	rebindCredential = "EXAMPLE_WIKI_API_KEY"
	// rebindKey is a fake key that the credentials double returns. It is not a real key.
	rebindKey = "fixture-key"
	// rebindIdentity is a documentation address for basic authentication.
	rebindIdentity = "reader@example.test"
)

// rebindHeader is the header of every spec the bindings build. The operations of a test follow it.
const rebindHeader = `version: 1
kind: example-wiki
summary: Example wiki reads and writes for the unit bindings.
endpoint:
  base_path: /v1
  host_suffix:
    - .example.test
auth:
  type: bearer
  credential_env: EXAMPLE_WIKI_API_KEY
limits:
  timeout_seconds: 20
operations:
`

// rebindSpec validates the header with the given operations, and fails when the document is refused.
func rebindSpec(operations string) (*spec.Spec, error) {
	return rebindDoc(rebindHeader + operations)
}

// rebindDoc validates a whole document, and fails when the document is refused.
func rebindDoc(doc string) (*spec.Spec, error) {
	res := spec.Validate([]byte(doc))
	if !res.Valid() {
		return nil, fmt.Errorf("the bound spec is refused: %w", res.Err())
	}
	return res.Spec, nil
}

// wireReplace returns doc with the first occurrence of from changed to to. It fails when from is absent, so a document
// edit can never silently do nothing.
func wireReplace(doc, from, to string) (string, error) {
	if !strings.Contains(doc, from) {
		return "", fmt.Errorf("the document has no %q to change", from)
	}
	return strings.Replace(doc, from, to, 1), nil
}

// rebindSource returns a source of the example kind, on a documentation host, with the example credential name.
func rebindSource() (contract.Source, error) {
	return wireSource(rebindKind, "https://docs.example.test")
}

// wireSource returns a source of the named kind on the endpoint, with the example credential name.
func wireSource(kindName, endpoint string) (contract.Source, error) {
	kinds, kindsErr := contract.NewKindSet(contract.KindDefinition{Name: kindName, Display: "", UsesIdentity: false})
	if kindsErr != nil {
		return contract.Source{}, kindsErr
	}
	kind, kindErr := kinds.Kind(kindName)
	sourceID, idErr := contract.NewSourceID("wiki-main")
	wantEndpoint, endpointErr := contract.NewEndpoint(endpoint)
	cred, credErr := contract.NewCredentialRef(rebindCredential)
	tags, tagsErr := contract.NewTagSet()
	if err := errors.Join(kindErr, idErr, endpointErr, credErr, tagsErr); err != nil {
		return contract.Source{}, err
	}
	return contract.NewSource(sourceID, kind, tags, wantEndpoint, cred), nil
}

// rebindCredentials is the credentials port of a binding. It returns the fake key for any name, and it counts the reads.
type rebindCredentials struct {
	mu    sync.Mutex
	calls int
}

// APIKey returns the fake key and counts the call.
func (c *rebindCredentials) APIKey(ref contract.CredentialRef) (contract.ApiKey, error) {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	return contract.NewApiKey(ref.Name(), rebindKey)
}

// rebindIdentities is the identity port of a binding. It returns a documentation address.
type rebindIdentities struct{}

// Identity returns the documentation address.
func (rebindIdentities) Identity(ref contract.IdentityRef) (contract.Identity, error) {
	return contract.NewIdentity(ref.Name(), rebindIdentity)
}

// rebindClock is the clock of a binding. It records each time limit and each wait, and it never reads the real clock
// or starts a timer. A binding sets sleepErr to end a wait with an error, and expired to make each request's time limit
// have already passed.
type rebindClock struct {
	mu       sync.Mutex
	limits   []time.Duration
	waits    []time.Duration
	sleepErr error
	expired  bool
}

// WithTimeout records the limit. An expired clock returns a context whose time limit has passed; any other clock returns
// a cancellable context with no timer.
func (c *rebindClock) WithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	c.mu.Lock()
	c.limits = append(c.limits, d)
	expired := c.expired
	c.mu.Unlock()
	if expired {
		return rebindExpiredContext{Context: parent}, func() {}
	}
	return context.WithCancel(parent)
}

// Sleep records the wait and returns at once with the error of the clock, which is nil unless a binding set one.
func (c *rebindClock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.waits = append(c.waits, d)
	return c.sleepErr
}

// recordedWaits returns a copy of the waits the engine asked for.
func (c *rebindClock) recordedWaits() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.waits...)
}

// recordedLimits returns a copy of the time limits the engine asked for.
func (c *rebindClock) recordedLimits() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.limits...)
}

// rebindExpiredContext is a context whose time limit has already passed. Its Done channel is closed and its Err is the
// deadline error, which is what a request sees once its time limit has fired.
type rebindExpiredContext struct {
	context.Context //nolint:containedctx // the type is a context: it reports a time limit that has passed
}

// Err returns the deadline error of a passed time limit.
func (rebindExpiredContext) Err() error { return context.DeadlineExceeded }

// Done returns a channel that is already closed.
func (rebindExpiredContext) Done() <-chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}

// rebindReply is one canned reply of the in-memory transport. A reply with err fails the request. A stalled reply waits
// for the request's context to end and returns that context's error, as a request that reached its time limit does.
type rebindReply struct {
	status  int
	header  http.Header
	body    string
	err     error
	stall   bool
	bodyErr error
}

// rebindFailingReader is a reply body that fails with its error at the first read, as a body that breaks while it is
// read does.
type rebindFailingReader struct {
	err error
}

// Read fails with the error of the reader.
func (r rebindFailingReader) Read([]byte) (int, error) {
	return 0, r.err
}

// rebindJSON returns a reply with a JSON body and the given status.
func rebindJSON(status int, body string) rebindReply {
	return rebindReply{status: status, header: http.Header{"Content-Type": {"application/json"}}, body: body}
}

// rebindRequest is one request that the in-memory transport received.
type rebindRequest struct {
	method string
	url    *url.URL
	header http.Header
	body   []byte
}

// rebindTransport is an in-memory round tripper. Its reply function picks the reply of each request by the request's
// index, and every request is recorded, so a binding can check what the engine sent.
type rebindTransport struct {
	mu       sync.Mutex
	reply    func(n int, req rebindRequest) rebindReply
	requests []rebindRequest
}

// rebindReplies answers the requests in order, one reply each. The last reply repeats once the others are used up.
func rebindReplies(replies ...rebindReply) *rebindTransport {
	return &rebindTransport{reply: func(n int, _ rebindRequest) rebindReply {
		if n >= len(replies) {
			return replies[len(replies)-1]
		}
		return replies[n]
	}}
}

// rebindFunc answers each request with the reply that fn picks for its index and its contents.
func rebindFunc(fn func(n int, req rebindRequest) rebindReply) *rebindTransport {
	return &rebindTransport{reply: fn}
}

// RoundTrip records the request, reads and closes its body, and returns the reply that the function picks for it.
func (tr *rebindTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body) //nolint:errcheck // an in-memory body; a short one is recorded as it is
		_ = req.Body.Close()           //nolint:errcheck // an in-memory body; the close only frees it
	}
	rec := rebindRequest{method: req.Method, url: req.URL, header: req.Header.Clone(), body: body}
	tr.mu.Lock()
	n := len(tr.requests)
	tr.requests = append(tr.requests, rec)
	fn := tr.reply
	tr.mu.Unlock()
	rep := fn(n, rec)
	if rep.stall {
		<-req.Context().Done()
		return nil, req.Context().Err()
	}
	if rep.err != nil {
		return nil, rep.err
	}
	header := rep.header.Clone()
	if header == nil {
		header = http.Header{}
	}
	var reader io.Reader = strings.NewReader(rep.body)
	if rep.bodyErr != nil {
		reader = io.MultiReader(strings.NewReader(rep.body), rebindFailingReader{err: rep.bodyErr})
	}
	return &http.Response{
		StatusCode:    rep.status,
		Header:        header,
		Body:          io.NopCloser(reader),
		ContentLength: int64(len(rep.body)),
		Request:       req,
	}, nil
}

// seen returns a copy of every request the transport received, in order.
func (tr *rebindTransport) seen() []rebindRequest {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return append([]rebindRequest(nil), tr.requests...)
}

// rebindStub builds the replay stub of a spec, and fails when an example of the spec does not bind.
func rebindStub(model *spec.Spec) (*replay.Stub, error) {
	stub, err := replay.New(model)
	if err != nil {
		return nil, fmt.Errorf("build the replay stub: %w", err)
	}
	return stub, nil
}

// wireExchange is one request as a scenario reads it, from the in-memory transport or from the replay stub.
type wireExchange struct {
	method   string
	path     string
	rawQuery string
	// target is everything of the address that the request names.
	target string
	header http.Header
	body   []byte
}

// wirePorts returns the ports of a binding that answers from an in-memory round tripper.
func wirePorts(clock engine.Clock, rt http.RoundTripper) engine.Ports {
	return engine.Ports{
		Credentials: &rebindCredentials{},
		Identities:  rebindIdentities{},
		Clock:       clock,
		Transport:   rt,
	}
}

// rebindEngine builds an engine for a spec over a round tripper and a clock.
func rebindEngine(model *spec.Spec, transport http.RoundTripper, clock engine.Clock, opts ...engine.Option) (*engine.Engine, error) {
	source, err := rebindSource()
	if err != nil {
		return nil, err
	}
	eng, err := engine.New(model, source, wirePorts(clock, transport), opts...)
	if err != nil {
		return nil, fmt.Errorf("build the engine: %w", err)
	}
	return eng, nil
}

// rebindIDs returns the id field of each item of a list record, in order.
func rebindIDs(rec contract.Record) []string {
	items := rec.Items()
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Str("id"))
	}
	return ids
}
