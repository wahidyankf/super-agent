package unit_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// The doubles and builders of the unit steps. Every double is in memory: no clock, file, environment variable, socket, or process
// is read. A gateway is built with NewWithBase, so its connection is a round tripper of this package or of the Kiwi stub.

const (
	// testHost is the endpoint host of the source. It is the Host header of every request and the TLS name.
	testHost = "kiwi.example.test"
	// testBase is the connection base of the in-memory transport. Its name never resolves, and no socket is opened.
	testBase = "https://kiwi-stub.invalid"
	// sentinelKey is a fake key. The stub accepts it, and no error text may contain it.
	sentinelKey = "sentinel-kiwi-key-7d3a91"
	// keyVariable names the key that the credentials double reports.
	keyVariable = "EXAMPLE_KIWI_API_KEY"
)

// epoch returns the fixed start of the fake clock.
func epoch() time.Time {
	return time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
}

// errHandshake is the failure of a TLS handshake that the server's certificate does not pass.
var errHandshake = errors.New("x509: certificate signed by unknown authority")

// kiwiSource returns the Kiwi source of the steps, whose endpoint is the test host.
func kiwiSource() (contract.Source, error) {
	sourceID, idErr := contract.NewSourceID("kiwi")
	endpoint, endpointErr := contract.NewEndpoint("https://" + testHost)
	ref, refErr := contract.NewCredentialRef(keyVariable)
	tags, tagsErr := contract.NewTagSet()
	if err := errors.Join(idErr, endpointErr, refErr, tagsErr); err != nil {
		return contract.Source{}, fmt.Errorf("setup: %w", err)
	}
	return contract.NewSource(sourceID, contract.KindKiwi, tags, endpoint, ref), nil
}

// staticCreds returns the fake key for every request.
type staticCreds struct{}

func (staticCreds) APIKey(contract.CredentialRef) (contract.ApiKey, error) {
	return contract.NewApiKey(keyVariable, sentinelKey)
}

// missingCreds reports an unset key variable, as the environment adapter does.
type missingCreds struct{}

func (missingCreds) APIKey(contract.CredentialRef) (contract.ApiKey, error) {
	return contract.NewApiKey(keyVariable, "")
}

// fakeClock is a clock the binding moves. A wait moves it past the wait and is recorded, so pacing and Retry-After are
// asserted without any real waiting.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: epoch()}
}

// Now returns the clock's time.
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Sleep records the wait and moves the clock past it.
func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.sleeps = append(c.sleeps, d)
	c.mu.Unlock()
	return ctx.Err()
}

// Advance moves the clock forward without a wait.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// Sleeps returns every recorded wait, in order.
func (c *fakeClock) Sleeps() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.sleeps...)
}

// gatewayOver returns a gateway for the source whose connection is transport.
func gatewayOver(transport http.RoundTripper, creds ports.Credentials, opts ...kiwi.Option) (*kiwi.Gateway, error) {
	source, err := kiwiSource()
	if err != nil {
		return nil, err
	}
	gateway, err := kiwi.NewWithBase(source, testBase, &http.Client{Transport: transport}, creds, opts...)
	if err != nil {
		return nil, fmt.Errorf("NewWithBase: %w", err)
	}
	return gateway, nil
}

// hermeticGateway returns a gateway whose pacing delay is zero, and whose stamps and waits go to the fake clock. No real
// time passes through it. The options in more replace those.
func hermeticGateway(transport http.RoundTripper, creds ports.Credentials, clock *fakeClock, more ...kiwi.Option) (*kiwi.Gateway, error) {
	opts := append([]kiwi.Option{kiwi.WithMinDelay(0), kiwi.WithClock(clock.Now), kiwi.WithSleep(clock.Sleep)}, more...)
	return gatewayOver(transport, creds, opts...)
}

// sampleDataset is the small Kiwi server most bindings read: one product with two plans, two cases, and the lookup tables.
func sampleDataset() kiwistub.Dataset {
	return kiwistub.Dataset{
		Products: []kiwistub.Product{{ID: 1, Name: "Example Portal"}, {ID: 2, Name: "Empty"}},
		Plans: []kiwistub.Plan{
			{ID: 1, Name: "Smoke", Product: 1, Text: "Run before each release.", Parent: 0},
			{ID: 2, Name: "Login", Product: 1, Parent: 1, Text: "Check the login flow."},
		},
		Cases: []kiwistub.Case{
			{ID: 12, Summary: "Login works", Text: "Open the login page.", Plans: []int{2}, Sortkey: 1, Status: 1, Priority: 2, Category: 1, Legacy: kiwistub.Legacy{}},
			{ID: 13, Summary: "Logout works", Text: "Log out.", Plans: []int{2}, Sortkey: 2, Status: 1, Priority: 2, Category: 1, Legacy: kiwistub.Legacy{}},
		},
		Categories: []kiwistub.Category{{ID: 1, Name: "Functional", Product: 1}, {ID: 4, Name: "Regression", Product: 1}, {ID: 5, Name: "Regression", Product: 1}},
		Priorities: []kiwistub.Priority{{ID: 2, Value: "P1"}},
		Statuses:   []kiwistub.Status{{ID: 1, Name: "CONFIRMED"}, {ID: 2, Name: "DRAFT"}},
	}
}

// treeOf reads the collection tree of a product the way a caller holds the text: the domain check comes first.
func treeOf(ctx context.Context, gateway *kiwi.Gateway, raw string) ([]contract.TreeNode, error) {
	id, err := contract.NewCollectionID(raw)
	if err != nil {
		return nil, err
	}
	return gateway.CollectionTree(ctx, id)
}

// docOf reads the document of a plan or a case the way a caller holds the text: the domain check comes first.
func docOf(ctx context.Context, gateway *kiwi.Gateway, raw string) (contract.SourceDocument, error) {
	id, err := contract.NewDocumentID(raw)
	if err != nil {
		return contract.SourceDocument{}, err
	}
	return gateway.Document(ctx, id)
}

// listProducts is the plainest call: a read of the product list.
func listProducts(ctx context.Context, gateway *kiwi.Gateway) error {
	_, err := gateway.ListCollections(ctx)
	return err
}

// addCase is the plainest write: case 12 added to plan 2.
func addCase(ctx context.Context, gateway *kiwi.Gateway) error {
	_, err := gateway.Write(ctx, contract.OpKiwiPlansAddCase, contract.NewArgs(map[string]any{"planId": "plan-2", "caseId": "case-12"}))
	return err
}

// createArgs returns the arguments of a create of the case "New case" in product-1, with the given category name.
func createArgs(category string) contract.Args {
	return contract.NewArgs(map[string]any{
		"summary": "New case", "product": "product-1", "category": category, "priority": "P1",
	})
}

// describe renders an error for a failure message. A nil error reads as such.
func describe(err error) string { return fmt.Sprintf("%v", err) }

// isKiwiKind reports whether err names the Kiwi kind.
func isKiwiKind(err error) bool {
	var ke contract.KindError
	return errors.As(err, &ke) && ke.Kind == contract.KindKiwi
}

// nodeIDs returns the ID of each node, in order.
func nodeIDs(nodes []contract.TreeNode) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.ID)
	}
	return out
}

// setOf returns the members of a list as a set.
func setOf(list []string) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, item := range list {
		set[item] = true
	}
	return set
}

// containsAll reports each wanted text that the text does not hold.
func containsAll(text string, wants ...string) error {
	var errs []error
	for _, want := range wants {
		if !strings.Contains(text, want) {
			errs = append(errs, fmt.Errorf("the text does not contain %q:\n%s", want, text))
		}
	}
	return errors.Join(errs...)
}

// containsNone reports each unwanted text that the text holds.
func containsNone(text string, unwanted ...string) error {
	var errs []error
	for _, bad := range unwanted {
		if strings.Contains(text, bad) {
			errs = append(errs, fmt.Errorf("the text holds %q:\n%s", bad, text))
		}
	}
	return errors.Join(errs...)
}

// inOrder reports an error unless each part appears in the text, after the one before it.
func inOrder(text string, parts ...string) error {
	last := -1
	for _, part := range parts {
		index := strings.Index(text, part)
		if index < 0 {
			return fmt.Errorf("the text does not contain %q:\n%s", part, text)
		}
		if index < last {
			return fmt.Errorf("%q comes before the part that should precede it:\n%s", part, text)
		}
		last = index
	}
	return nil
}

// call is one request as an in-memory server receives it: the JSON-RPC method and id, and the headers the adapter sets.
type call struct {
	method string
	id     int64
	host   string
	auth   string
	cookie string
}

// readCall reads the request's method and id, and puts its body back, so the request can still be answered.
func readCall(req *http.Request) call {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body) //nolint:errcheck // an in-memory body; a short one leaves an empty method
		_ = req.Body.Close()           //nolint:errcheck // an in-memory body; the close only frees it
		req.Body = io.NopCloser(bytes.NewReader(body))
	}
	var env struct {
		Method string `json:"method"`
		ID     int64  `json:"id"`
	}
	_ = json.Unmarshal(body, &env) //nolint:errcheck // a body that is not JSON is recorded with an empty method
	return call{method: env.Method, id: env.ID, host: req.Host, auth: req.Header.Get("Authorization"), cookie: req.Header.Get("Cookie")}
}

// httpResponse builds an in-memory reply with a status, optional extra headers, and a body.
func httpResponse(req *http.Request, status int, header http.Header, body string) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	header.Set("Content-Type", "application/json")
	return &http.Response{
		Status:        http.StatusText(status),
		StatusCode:    status,
		Header:        header,
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}
}

// rpcReply answers a request with a JSON-RPC 2.0 envelope that holds the request's own id and the given result.
func rpcReply(req *http.Request, c call, result string, header http.Header) *http.Response {
	return httpResponse(req, http.StatusOK, header, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":%s}`, c.id, result))
}

// scripted answers each request with serve. It records every request before serve answers, so a request that serve
// refuses still counts as sent.
type scripted struct {
	mu    sync.Mutex
	seen  []call
	serve func(req *http.Request, c call) (*http.Response, error)
}

// RoundTrip records the request and answers it.
func (s *scripted) RoundTrip(req *http.Request) (*http.Response, error) {
	c := readCall(req)
	s.mu.Lock()
	s.seen = append(s.seen, c)
	s.mu.Unlock()
	return s.serve(req, c)
}

// requests returns every request the scripted server recorded, in order.
func (s *scripted) requests() []call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]call(nil), s.seen...)
}

// countMethod returns how many recorded calls named the method.
func countMethod(calls []call, method string) int {
	count := 0
	for _, c := range calls {
		if c.method == method {
			count++
		}
	}
	return count
}

// shaped answers the methods it names with the given result, and passes every other call to next. It shapes a reply
// that the stub cannot produce, such as a list where an object is expected.
type shaped struct {
	next    http.RoundTripper
	results map[string]string
}

// RoundTrip answers a named method, or passes the request on.
func (s shaped) RoundTrip(req *http.Request) (*http.Response, error) {
	c := readCall(req)
	result, ok := s.results[c.method]
	if !ok {
		return s.next.RoundTrip(req)
	}
	return rpcReply(req, c, result, nil), nil
}

// brokenBody is a reply body that ends with a read error, as a connection that breaks mid-reply does.
type brokenBody struct{ sent bool }

// Read returns a little of the reply, then fails.
func (b *brokenBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		return copy(p, `{"jsonrpc":"2.0"`), nil
	}
	return 0, io.ErrUnexpectedEOF
}

// Close does nothing: the body holds no connection.
func (b *brokenBody) Close() error { return nil }

// handshakeRT fails every connection at its TLS handshake, as a server with an untrusted certificate does. It reports the
// failure to the request's trace, as the transport does, and the request never reaches the server it would dial.
type handshakeRT struct{}

// RoundTrip reports the failed handshake and returns the failure.
func (handshakeRT) RoundTrip(req *http.Request) (*http.Response, error) {
	if tr := httptrace.ContextClientTrace(req.Context()); tr != nil && tr.TLSHandshakeDone != nil {
		tr.TLSHandshakeDone(tls.ConnectionState{}, errHandshake)
	}
	return nil, errHandshake
}

// deterministicReader feeds key generation from a counter, so the certificate is the same on every run.
type deterministicReader struct{ n byte }

// Read fills buf with a counter stream.
func (r *deterministicReader) Read(buf []byte) (int, error) {
	for i := range buf {
		r.n++
		buf[i] = r.n
	}
	return len(buf), nil
}

// trustedCertificatePEM returns a self-signed certificate in PEM form for a client to trust. It names no host and
// touches no network.
func trustedCertificatePEM() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), &deterministicReader{})
	if err != nil {
		return nil, fmt.Errorf("GenerateKey: %w", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "kiwi.example.test"},
		NotBefore:    time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC),
	}
	der, err := x509.CreateCertificate(&deterministicReader{}, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("CreateCertificate: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}
