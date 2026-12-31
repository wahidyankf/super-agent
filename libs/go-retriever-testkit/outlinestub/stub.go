// Package outlinestub is a scripted stand-in for the Outline API. It replays the
// fixtures in testdata, applies scripted faults, and records every request, so a
// test can assert the calls the client made.
//
// The fixtures are sanitized, hand-written copies of the public response shapes
// in the Outline OpenAPI schema. They hold no key, no private text, and only fake
// content. Re-recording them is a manual step; nothing here calls the real API.
//
// The same Stub serves two transports. New gives an in-process RoundTripper with
// no socket, for unit tests. Start listens on a TLS loopback port through
// httptest, for integration and end-to-end tests.
package outlinestub

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// caFileMode keeps the written CA file to its owner.
const caFileMode = 0o600

// apiPrefix is the path prefix of every Outline method.
const apiPrefix = "/api/"

// maxRequestBody caps what the stub reads from a request, so a broken test cannot exhaust memory.
const maxRequestBody = 1 << 20

// errConnectionDropped is what the in-process transport returns for a dropped connection.
var errConnectionDropped = errors.New("connection reset by peer")

// errRefusedHost is what the in-process transport returns for a host it does not answer. It names no host.
var errRefusedHost = errors.New("outlinestub: refused a host that is not a loopback address or a .invalid name")

// answerableHost reports whether the in-process stub may answer a request to host: a loopback address, localhost, or a
// name under .invalid, which never resolves on the internet (RFC 2606).
func answerableHost(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".invalid") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Collection is one collection the stub holds.
type Collection struct {
	ID   string `json:"ID"`
	Name string `json:"Name"`
}

// Document is one document the stub holds. ParentID is "" for a root document.
// Documents of one collection are listed in slice order among their siblings.
type Document struct {
	ID           string `json:"ID"`
	CollectionID string `json:"CollectionID"`
	ParentID     string `json:"ParentID"`
	Title        string `json:"Title"`
	URL          string `json:"URL"`
	Markdown     string `json:"Markdown"`
}

// Fault is a scripted answer that replaces the normal replay.
//
// Method, when set, limits the fault to requests for that Outline method. Hang and
// Drop act on the transport: Hang never answers, and Drop closes the connection.
// Otherwise Status sets the HTTP status. A zero Status with no Body
// or EchoAuthorization leaves the normal replay in place. A status of 400 or
// above gets the matching sanitized error body unless Body or EchoAuthorization
// replaces it.
type Fault struct {
	Method            string `json:"Method"`
	Status            int    `json:"Status"`
	RetryAfter        string `json:"RetryAfter"`
	Location          string `json:"Location"`
	Body              string `json:"Body"`
	EchoAuthorization bool   `json:"EchoAuthorization"`
	Hang              bool   `json:"Hang"`
	Drop              bool   `json:"Drop"`
}

// Request is one request the stub received, in arrival order. Method is the Outline
// method name, such as "collections.list". HTTPMethod is the HTTP verb, such as "POST".
// Secure is true when the request arrived over TLS, or, for an in-process request, when
// its URL scheme is https.
type Request struct {
	Method        string    `json:"Method"`
	HTTPMethod    string    `json:"HTTPMethod"`
	Secure        bool      `json:"Secure"`
	Path          string    `json:"Path"`
	Host          string    `json:"Host"`
	Authorization string    `json:"Authorization"`
	Offset        int       `json:"Offset"`
	Limit         int       `json:"Limit"`
	ID            string    `json:"ID"`
	At            time.Time `json:"At"`
	Status        int       `json:"Status"`
	// ContentType and APIVersion are the Content-Type and X-API-Version headers as sent. ClientVersion is the
	// X-Client-Version header, which Retriever must never send.
	ContentType   string `json:"ContentType"`
	APIVersion    string `json:"APIVersion"`
	ClientVersion string `json:"ClientVersion"`
	// Body is the JSON body as the client wrote it, with every key. A missing body is nil.
	Body map[string]any `json:"Body"`
}

// Option configures a Stub at construction.
type Option func(*Stub)

// WithCollections sets the collections the stub holds, in listing order.
func WithCollections(collections ...Collection) Option {
	return func(s *Stub) {
		s.collections = append([]Collection(nil), collections...)
	}
}

// WithDocuments sets the documents the stub holds.
func WithDocuments(documents ...Document) Option {
	return func(s *Stub) {
		s.documents = append([]Document(nil), documents...)
	}
}

// WithClock sets the clock that stamps each request. The default is time.Now.
func WithClock(now func() time.Time) Option {
	return func(s *Stub) {
		s.now = now
	}
}

// WithFullPages makes collections.list answer a full page of 25 items whatever
// the offset, so a test can drive the client into its page cap.
func WithFullPages() Option {
	return func(s *Stub) {
		s.fullPages = true
	}
}

// NumberedCollections returns n collections named col-001 to col-nnn, in order.
func NumberedCollections(n int) []Collection {
	out := make([]Collection, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, Collection{
			ID:   fmt.Sprintf("col-%03d", i),
			Name: fmt.Sprintf("Collection %03d", i),
		})
	}
	return out
}

// Account is the signed-in user and team that auth.info answers with. Its e-mail address is fixed, and it is never
// meant to reach an output.
type Account struct {
	User string `json:"User"`
	Team string `json:"Team"`
}

// defaultAccount is the account of a stub that a scenario has not set.
func defaultAccount() Account { return Account{User: "Fixture Author", Team: "Fixture Team"} }

// Stub is a scripted Outline API. Its methods are safe for concurrent use.
type Stub struct {
	mu          sync.Mutex
	collections []Collection
	documents   []Document
	fullPages   bool
	now         func() time.Time
	fault       Fault
	faultLeft   int // -1 applies the fault to every request; n applies it to the next n
	requests    []Request
	inFlight    int
	peak        int
	done        chan struct{}
	closeOnce   sync.Once
	server      *httptest.Server
	// listen opens the listening socket of Start. Nil means the loopback default.
	listen func(network, address string) (net.Listener, error)
	// certNow dates the certificate of Start. Nil means the package clock, tlsNow.
	certNow func() time.Time
	// certRandom is the entropy source of the certificate of Start. Nil means crypto/rand.
	certRandom io.Reader
	// writeCA writes the CA file of WriteCAFile. Nil means the package writer, writeFile.
	writeCA func(name string, data []byte, perm os.FileMode) error

	// unoffered names the methods the server does not offer: each answers 404 "Endpoint not found", as the router does.
	unoffered map[string]bool
	// replies holds the fixed answers that SetReply gives, by method.
	replies map[string]reply
	// ignoreVersion makes documents.info answer the unwrapped shape whatever X-API-Version says.
	ignoreVersion bool
	// editorOnly makes documents.info answer editor data with no Markdown text, the shape of version 3.
	editorOnly bool
	account    Account
	// refused counts the in-process requests whose host was neither a loopback address nor a .invalid name. Such a
	// request is never answered and never recorded, so a test can prove that nothing reached a real host.
	refused int
	// holdHook runs once for each held request, before the wait. Nil means no hook.
	holdHook func()
	// attach holds what the attachment flows answer with, as the SetAttachment setters change it.
	attach attachmentState
}

// Refused returns how many in-process requests the stub refused because their host was not a loopback address or a
// .invalid name. A test that sends writes asserts that it is zero.
func (s *Stub) Refused() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refused
}

// New returns a Stub that answers through RoundTripper only. It opens no socket.
func New(opts ...Option) *Stub {
	stub := &Stub{
		now:  time.Now,
		done: make(chan struct{}),
	}
	for _, opt := range opts {
		opt(stub)
	}
	return stub
}

// Start returns a Stub listening on a TLS loopback port. Tb.Cleanup closes it.
func Start(tb testing.TB, opts ...Option) *Stub {
	tb.Helper()
	stub := New(opts...)
	listen := stub.listen
	if listen == nil {
		listen = listenTCP
	}
	now := tlsNow
	if stub.certNow != nil {
		now = stub.certNow
	}
	srv, err := newTLSServer(stub, listen, now, stub.entropy())
	if err != nil {
		tb.Fatalf("outlinestub: start the TLS server: %v", err)
	}
	stub.server = srv
	tb.Cleanup(stub.Close)
	return stub
}

// WithListener sets the function that opens the listening socket of Start. The default opens a real loopback port. A unit test
// passes an in-memory listener, so the stub opens no socket.
func WithListener(listen func(network, address string) (net.Listener, error)) Option {
	return func(s *Stub) { s.listen = listen }
}

// WithCertificateClock sets the clock that dates the certificate of Start. A client that verifies at the same clock then
// accepts it. Without the option the certificate is dated by the package clock.
func WithCertificateClock(now func() time.Time) Option {
	return func(s *Stub) { s.certNow = now }
}

// WithCertificateRandom sets the entropy source of the certificate of Start. The default is crypto/rand. A unit test passes
// a fixed source, so the certificate it makes does not depend on real entropy.
func WithCertificateRandom(random io.Reader) Option {
	return func(s *Stub) { s.certRandom = random }
}

// WithCAWriter sets the writer of the CA file of WriteCAFile. The default writes the real file. A unit test passes a writer
// that records the name, the bytes, and the mode, so it writes no file.
func WithCAWriter(write func(name string, data []byte, perm os.FileMode) error) Option {
	return func(s *Stub) { s.writeCA = write }
}

// URL returns the base URL of a started Stub, or "" for an in-process Stub.
func (s *Stub) URL() string {
	if s.server == nil {
		return ""
	}
	return s.server.URL
}

// errNotStarted is the error of a call that needs the TLS server of a stub that was never started.
var errNotStarted = errors.New("outlinestub: the stub is not started")

// CAPEM returns the PEM certificate a client must trust to reach a started Stub.
func (s *Stub) CAPEM() ([]byte, error) {
	if s.server == nil {
		return nil, errNotStarted
	}
	cert := s.server.Certificate()
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), nil
}

// writeFile writes the CA file of WriteCAFile. A unit test replaces it, so it writes no file.
//
//nolint:gochecknoglobals // a test seam: a unit test replaces it to reach a failure path without the real effect
var writeFile = os.WriteFile

// WriteCAFile writes the CA PEM into dir and returns its path.
func (s *Stub) WriteCAFile(dir string) (string, error) {
	data, err := s.CAPEM()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "outline-stub-ca.pem")
	write := writeFile
	if s.writeCA != nil {
		write = s.writeCA
	}
	if err := write(path, data, caFileMode); err != nil {
		return "", fmt.Errorf("outlinestub: write CA file: %w", err)
	}
	return path, nil
}

// Client returns an HTTP client that trusts a started Stub's certificate.
func (s *Stub) Client() *http.Client {
	if s.server == nil {
		return nil
	}
	return s.server.Client()
}

// RoundTripper returns a transport that answers in-process, with no socket.
func (s *Stub) RoundTripper() http.RoundTripper {
	return inProcess{stub: s}
}

// SetFault applies f to every request from now on. A zero Fault clears it.
func (s *Stub) SetFault(f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fault = f
	s.faultLeft = -1
}

// SetFaultFirst applies f to the next n requests only, then the normal replay resumes.
func (s *Stub) SetFaultFirst(n int, f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fault = f
	s.faultLeft = n
}

// SetDataset replaces the collections and documents the stub holds, from the next request on.
// It copies both slices, so the caller may change its own slices afterwards. It is safe for
// concurrent use, and a request already in flight answers from the data it started with.
func (s *Stub) SetDataset(collections []Collection, documents []Document) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.collections = append([]Collection(nil), collections...)
	s.documents = append([]Document(nil), documents...)
}

// SetFullPages turns the full-page answer of collections.list on or off, from the next request on.
// It is safe for concurrent use.
func (s *Stub) SetFullPages(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fullPages = on
}

// SetUnoffered makes the stub refuse the named methods as an older or newer router would: a 404 whose message is
// "Endpoint not found". It replaces the earlier list, and it is safe for concurrent use.
func (s *Stub) SetUnoffered(methods ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unoffered = map[string]bool{}
	for _, m := range methods {
		s.unoffered[m] = true
	}
}

// SetReply answers every call of one Outline method with the given status and JSON body, in place of the replay. A
// scenario uses it to state the exact reply it wants a read to project. It replaces an earlier reply of the method, and
// it is safe for concurrent use.
func (s *Stub) SetReply(method string, status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The map is copied, never changed in place, because a snapshot holds the map it was taken with.
	next := make(map[string]reply, len(s.replies)+1)
	maps.Copy(next, s.replies)
	next[method] = reply{
		status: status,
		header: http.Header{"Content-Type": []string{"application/json"}},
		body:   []byte(body),
	}
	s.replies = next
}

// SetIgnoreAPIVersion makes documents.info answer the unwrapped shape whatever X-API-Version the client sends.
func (s *Stub) SetIgnoreAPIVersion(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ignoreVersion = on
}

// SetEditorOnlyDocuments makes documents.info answer editor data with no Markdown text, as a server at version 3 does.
func (s *Stub) SetEditorOnlyDocuments(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.editorOnly = on
}

// SetAccount sets the user and the team that auth.info answers with. An empty field keeps the default.
func (s *Stub) SetAccount(user, team string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.account = Account{User: user, Team: team}
}

// Requests returns a copy of every request received, in arrival order.
func (s *Stub) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Calls counts the requests received for one Outline method, such as "collections.list".
func (s *Stub) Calls(method string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, r := range s.requests {
		if r.Method == method {
			count++
		}
	}
	return count
}

// PeakInFlight returns the most requests that were inside the handler at once.
func (s *Stub) PeakInFlight() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peak
}

// SetHoldHook sets a function that a held request calls once, before its wait for the request's end or the stub's close.
// A test sets it to end the hold on its own clock. Nil clears it.
func (s *Stub) SetHoldHook(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holdHook = f
}

// runHoldHook calls the hold hook, when one is set, before a held request waits.
func (s *Stub) runHoldHook() {
	s.mu.Lock()
	f := s.holdHook
	s.mu.Unlock()
	if f != nil {
		f()
	}
}

// Close stops a started Stub and releases any request that is still hanging.
// It is safe to call more than once, and it does nothing for an in-process Stub.
func (s *Stub) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		if s.server != nil {
			s.server.Close()
		}
	})
}

// ServeHTTP answers one request on the TLS listener.
func (s *Stub) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	rep := s.handle(req, req.TLS != nil)
	switch {
	case rep.hang:
		s.runHoldHook()
		select {
		case <-req.Context().Done():
		case <-s.done:
		}
	case rep.drop:
		hijacker, ok := writer.(http.Hijacker)
		if !ok {
			return
		}
		conn, _, err := hijacker.Hijack()
		if err != nil {
			return
		}
		_ = conn.Close() //nolint:errcheck // the connection is dropped on purpose, and a failed close drops it too
	default:
		maps.Copy(writer.Header(), rep.header)
		writer.WriteHeader(rep.status)
		_, _ = writer.Write(rep.body) //nolint:errcheck // the client sees a failed write as its own error
	}
}

// handle records the request, decides the answer, and returns it. secure says whether the
// request arrived over TLS. It holds the lock only to read or write state, so overlapping
// requests remain visible to PeakInFlight.
func (s *Stub) handle(req *http.Request, secure bool) reply {
	method := methodOf(req.URL.Path)
	decoded, raw, bodyErr := requestInput(req, method)
	auth := req.Header.Get("Authorization")
	version := apiVersionOf(req.Header.Get("X-Api-Version"))

	s.mu.Lock()
	idx := len(s.requests)
	s.requests = append(s.requests, Request{
		Method:        method,
		HTTPMethod:    req.Method,
		Secure:        secure,
		Path:          req.URL.Path,
		Host:          req.Host,
		Authorization: auth,
		Offset:        decoded.Offset,
		Limit:         decoded.Limit,
		ID:            decoded.ID,
		At:            s.now(),
		ContentType:   req.Header.Get("Content-Type"),
		APIVersion:    req.Header.Get("X-Api-Version"),
		ClientVersion: req.Header.Get("X-Client-Version"),
		Body:          raw,
		Status:        0,
	})
	s.inFlight++
	if s.inFlight > s.peak {
		s.peak = s.inFlight
	}
	snap := s.snapshot()
	s.mu.Unlock()

	rep := snap.respond(call{
		httpMethod: req.Method,
		method:     method,
		host:       req.Host,
		in:         decoded,
		bodyErr:    bodyErr,
		auth:       auth,
		version:    version,
	})

	s.mu.Lock()
	s.requests[idx].Status = rep.status
	s.inFlight--
	s.mu.Unlock()
	return rep
}

// snapshot copies the state a reply needs. It consumes one use of a limited fault. The caller holds s.mu.
func (s *Stub) snapshot() snapshot {
	snap := snapshot{
		collections:   s.collections,
		documents:     s.documents,
		fullPages:     s.fullPages,
		unoffered:     s.unoffered,
		replies:       s.replies,
		ignoreVersion: s.ignoreVersion,
		editorOnly:    s.editorOnly,
		account:       s.accountOrDefault(),
		attach:        s.attach,
	}
	if s.faultLeft != 0 {
		if s.faultLeft > 0 {
			s.faultLeft--
		}
		if s.fault != (Fault{}) {
			snap.fault = s.fault
		}
	}
	return snap
}

// inProcess is the RoundTripper of an in-process Stub.
type inProcess struct {
	stub *Stub
}

// RoundTrip answers one request synchronously, without a socket. A request to a host that is neither a loopback address
// nor a .invalid name is refused and counted, so the in-process stub never stands in for a real wiki.
func (t inProcess) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close() //nolint:errcheck // the handler reads the body first, so the close only frees it
	}
	if err := req.Context().Err(); err != nil {
		return nil, err //nolint:wrapcheck // the caller's own cancellation is returned as it is
	}
	if !answerableHost(req.URL.Hostname()) {
		t.stub.mu.Lock()
		t.stub.refused++
		t.stub.mu.Unlock()
		return nil, errRefusedHost
	}
	rep := t.stub.handle(req, req.URL.Scheme == "https")
	switch {
	case rep.hang:
		return nil, context.DeadlineExceeded
	case rep.drop:
		return nil, errConnectionDropped
	}
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", rep.status, http.StatusText(rep.status)),
		StatusCode:    rep.status,
		Header:        rep.header,
		Body:          io.NopCloser(bytes.NewReader(rep.body)),
		ContentLength: int64(len(rep.body)),
		Request:       req,
	}, nil
}

// readBody decodes the JSON body of a request. It returns the fields the replay uses, and every key of the body. A
// missing body is an empty request.
func readBody(r *http.Request) (requestBody, map[string]any, error) {
	var input requestBody
	if r.Body == nil {
		return input, nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBody))
	if err != nil {
		return input, nil, fmt.Errorf("outlinestub: read request body: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return input, nil, nil
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return input, nil, fmt.Errorf("outlinestub: decode request body: %w", err)
	}
	if err := json.Unmarshal(data, &input); err != nil {
		return input, raw, fmt.Errorf("outlinestub: decode request body: %w", err)
	}
	return input, raw, nil
}

// requestBody is the JSON body the client sends to an Outline method.
type requestBody struct {
	Offset       int    `json:"offset"`
	Limit        int    `json:"limit"`
	ID           string `json:"id"`
	Query        string `json:"query"`
	CollectionID string `json:"collectionId"`
}

// apiVersionOf reads the X-API-Version header. A missing or non-numeric value is version 0, the server's default.
func apiVersionOf(header string) int {
	n, err := strconv.Atoi(strings.TrimSpace(header))
	if err != nil {
		return 0
	}
	return n
}

// accountOrDefault returns the account the stub answers with. The caller holds s.mu.
func (s *Stub) accountOrDefault() Account {
	acc := defaultAccount()
	if s.account.User != "" {
		acc.User = s.account.User
	}
	if s.account.Team != "" {
		acc.Team = s.account.Team
	}
	return acc
}
