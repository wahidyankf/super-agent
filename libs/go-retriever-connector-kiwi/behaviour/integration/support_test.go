//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"sync"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// The servers and builders of the integration steps. Each scenario serves the testkit's Kiwi stub on a real TLS listener of the loopback
// address. The certificate is valid for the endpoint host and for 127.0.0.1, so the adapter's TLS name check runs against a
// real handshake. No step reaches a host outside the machine, and no step needs a real secret.

const (
	testHost    = "kiwi.example.test"
	sentinelKey = "sentinel-kiwi-key-7d3a91"
	keyVariable = "EXAMPLE_KIWI_API_KEY"
	// serverHeaderTimeout bounds how long the test server waits for a request's headers.
	serverHeaderTimeout = 10 * time.Second
)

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

// missingCreds reports an unset key variable.
type missingCreds struct{}

func (missingCreds) APIKey(contract.CredentialRef) (contract.ApiKey, error) {
	return contract.NewApiKey(keyVariable, "")
}

// recorder is a wait that records each pause and returns at once, so a Retry-After is seen without a real wait.
type recorder struct {
	mu    sync.Mutex
	waits []time.Duration
}

// Sleep records the wait.
func (r *recorder) Sleep(ctx context.Context, d time.Duration) error {
	r.mu.Lock()
	r.waits = append(r.waits, d)
	r.mu.Unlock()
	return ctx.Err()
}

// Waits returns every recorded wait, in order.
func (r *recorder) Waits() []time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]time.Duration(nil), r.waits...)
}

// sampleDataset is the small Kiwi server most scenarios read: two products, two plans, two cases, and the lookup tables.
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

// newStub returns a stub that accepts the test key and serves the dataset.
func newStub(d kiwistub.Dataset) *kiwistub.Stub {
	return kiwistub.New(sentinelKey, kiwistub.WithDataset(d))
}

// loopbackCertificate returns a self-signed certificate for the endpoint host and for the loopback address, with its PEM form,
// which a client trusts.
func loopbackCertificate() (tls.Certificate, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("GenerateKey: %w", err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: testHost},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{testHost},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("CreateCertificate: %w", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// wireSeen is what the server saw of one request: its TLS name, its Host header, and its Cookie header.
type wireSeen struct {
	ServerName string
	Host       string
	Cookie     string
	Secure     bool
}

// wireLog keeps what the server saw of each request. It is outside every wrapper, so it sees a request that a wrapper answers
// itself.
type wireLog struct {
	mu   sync.Mutex
	rows []wireSeen
}

// add keeps one request.
func (l *wireLog) add(s wireSeen) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rows = append(l.rows, s)
}

// all returns every request kept, in order.
func (l *wireLog) all() []wireSeen {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]wireSeen(nil), l.rows...)
}

// count returns how many requests were kept.
func (l *wireLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.rows)
}

// seenOf returns what the server sees of a request.
func seenOf(r *http.Request) wireSeen {
	s := wireSeen{Host: r.Host, Cookie: r.Header.Get("Cookie"), Secure: r.TLS != nil}
	if r.TLS != nil {
		s.ServerName = r.TLS.ServerName
	}
	return s
}

// kiwiServer is a running TLS listener over the stub. Base is its connection base on the loopback address, Client trusts its
// certificate, CA is the PEM a client trusts, and Log keeps what it saw. Close stops the listener.
type kiwiServer struct {
	Base   string
	Client *http.Client
	CA     []byte
	Stub   *kiwistub.Stub
	Log    *wireLog
	Close  func() error
}

// serveKiwi serves the stub, or the handler that wrap builds around it, on a loopback TLS listener.
func serveKiwi(ctx context.Context, stub *kiwistub.Stub, wrap func(http.Handler) http.Handler) (kiwiServer, error) {
	cert, caPEM, err := loopbackCertificate()
	if err != nil {
		return kiwiServer{}, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return kiwiServer{}, errors.New("the test certificate did not parse")
	}
	var inner http.Handler = stub
	if wrap != nil {
		inner = wrap(stub)
	}
	log := &wireLog{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(seenOf(r))
		inner.ServeHTTP(w, r)
	})
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return kiwiServer{}, fmt.Errorf("listen: %w", err)
	}
	srv := &http.Server{
		Handler:           handler,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: serverHeaderTimeout,
	}
	go func() {
		_ = srv.Serve(tls.NewListener(listener, srv.TLSConfig)) //nolint:errcheck // Serve returns ErrServerClosed once the test closes the server
	}()
	client := &http.Client{Transport: &http.Transport{
		Proxy:           nil,
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}}
	return kiwiServer{Base: "https://" + listener.Addr().String(), Client: client, CA: caPEM, Stub: stub, Log: log, Close: srv.Close}, nil
}

// rpcMux records the method of each call the server receives. It answers the methods named in results with the JSON-RPC result
// given, and passes every other call on to the stub. The stub cannot give a shaped result, so this wrapper gives one.
type rpcMux struct {
	mu      sync.Mutex
	methods []string
	results map[string]string
}

// wrap is the handler wrapper of the mux.
func (m *rpcMux) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body) //nolint:errcheck // a body cut short passes on to the stub, which refuses it
		_ = request.Body.Close()            //nolint:errcheck // the server owns the request body; the close only frees it
		var env struct {
			Method string          `json:"method"`
			ID     json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(body, &env) //nolint:errcheck // a body that is not JSON has no method, so it passes on to the stub
		m.mu.Lock()
		m.methods = append(m.methods, env.Method)
		result, shaped := m.results[env.Method]
		m.mu.Unlock()
		if !shaped {
			request.Body = io.NopCloser(bytes.NewReader(body))
			next.ServeHTTP(writer, request)
			return
		}
		requestID := string(env.ID)
		if requestID == "" {
			requestID = "1"
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte(`{"jsonrpc":"2.0","id":` + requestID + `,"result":` + result + `}`)) //nolint:errcheck // the client sees a failed write as its own error
	})
}

// count returns how many calls of the method the server received.
func (m *rpcMux) count(method string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	total := 0
	for _, got := range m.methods {
		if got == method {
			total++
		}
	}
	return total
}

// breakBody answers 200 with the start of a body that is cut short, then closes the connection. The declared length is longer
// than what is sent, so the client sees the body end early.
func breakBody(_ http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.Header().Set("Content-Length", "1000")
		writer.WriteHeader(http.StatusOK)
		// Each step below breaks the reply on purpose, so an error from it is the point and not a fault of the test.
		_, _ = writer.Write([]byte(`{"jsonrpc":"2.0"`)) //nolint:errcheck // the reply is cut short on purpose
		_ = http.NewResponseController(writer).Flush()  //nolint:errcheck // the reply is cut short on purpose
		if conn, _, err := http.NewResponseController(writer).Hijack(); err == nil {
			_ = conn.Close() //nolint:errcheck // the connection is dropped on purpose
		}
	})
}

// gatewayAt returns a gateway that connects to the server, with no pacing delay unless opts set one.
func gatewayAt(srv kiwiServer, creds ports.Credentials, opts ...kiwi.Option) (*kiwi.Gateway, error) {
	all := append([]kiwi.Option{kiwi.WithMinDelay(0)}, opts...)
	return newGateway(srv.Base, srv.Client, creds, all...)
}

// untrustingGateway returns a gateway that trusts only the system roots, so the stub's certificate fails its handshake.
func untrustingGateway(base string) (*kiwi.Gateway, error) {
	return newGateway(base, &http.Client{}, staticCreds{}, kiwi.WithMinDelay(0))
}

// newGateway returns a gateway of the Kiwi source that connects to base with client.
func newGateway(base string, client *http.Client, creds ports.Credentials, opts ...kiwi.Option) (*kiwi.Gateway, error) {
	source, err := kiwiSource()
	if err != nil {
		return nil, err
	}
	gateway, err := kiwi.NewWithBase(source, base, client, creds, opts...)
	if err != nil {
		return nil, fmt.Errorf("NewWithBase: %w", err)
	}
	return gateway, nil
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
