//go:build integration

package integration_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// The support of the integration bindings. The bindings reach a real loopback server over real TLS, with real timers,
// and no request leaves the machine.

// loopHost is the documentation host of the example specs, which the test resolves to the loopback address.
const loopHost = "docs.example.test"

// loopKey is a fake key that the credentials double returns. It is not a real key.
const loopKey = "integration-fake-key"

// loopHeader is the header of every spec of these bindings. The time limit is the spec's own, and the bindings lower it.
const loopHeader = `version: 1
kind: example-wiki
summary: Example wiki reads and writes for the integration bindings.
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

// loopOps are one read and one write of the example wiki.
const loopOps = `  - id: example-wiki.docs.get
    summary: Read one document.
    access: read
    method: GET
    path: /docs/{id}
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        title:
          pointer: /title
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
        expect:
          title: First document
  - id: example-wiki.docs.create
    summary: Create one document.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Name
        in: body
        required: true
    body:
      title: "{{title}}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          title: First document
        response:
          status: 201
          body:
            id: doc-1
        expect:
          id: doc-1
`

// The operations of loopOps.
const (
	loopRead  = "example-wiki.docs.get"
	loopWrite = "example-wiki.docs.create"
)

// loopDocArgs are the arguments of the read of loopOps.
func loopDocArgs() contract.Args {
	return contract.NewArgs(map[string]any{"id": "doc-1"})
}

// loopTitleArgs are the arguments of the write of loopOps.
func loopTitleArgs() contract.Args {
	return contract.NewArgs(map[string]any{"title": "First document"})
}

// loopSpec validates the header with the operations, with the given time limit in seconds.
func loopSpec(timeoutSeconds string) (*spec.Spec, error) {
	doc := strings.Replace(loopHeader, "timeout_seconds: 20", "timeout_seconds: "+timeoutSeconds, 1) + loopOps
	res := spec.Validate([]byte(doc))
	if !res.Valid() {
		return nil, fmt.Errorf("the bound spec is refused: %w", res.Err())
	}
	return res.Spec, nil
}

// loopSource returns a source of the example kind, on the documentation host, with the example credential name.
func loopSource() (contract.Source, error) {
	kinds, kindsErr := contract.NewKindSet(contract.KindDefinition{Name: "example-wiki", Display: "", UsesIdentity: false})
	if kindsErr != nil {
		return contract.Source{}, kindsErr
	}
	kind, kindErr := kinds.Kind("example-wiki")
	sourceID, idErr := contract.NewSourceID("wiki-main")
	endpoint, endpointErr := contract.NewEndpoint("https://" + loopHost)
	cred, credErr := contract.NewCredentialRef("EXAMPLE_WIKI_API_KEY")
	tags, tagsErr := contract.NewTagSet()
	if err := errors.Join(kindErr, idErr, endpointErr, credErr, tagsErr); err != nil {
		return contract.Source{}, err
	}
	return contract.NewSource(sourceID, kind, tags, endpoint, cred), nil
}

// loopCredentials is the credentials port of the bindings. It returns the fake key.
type loopCredentials struct{}

// APIKey returns the fake key for the reference.
func (loopCredentials) APIKey(ref contract.CredentialRef) (contract.ApiKey, error) {
	return contract.NewApiKey(ref.Name(), loopKey)
}

// loopClock is the real clock: its time limits and its waits run on real timers.
type loopClock struct{}

// WithTimeout returns a context with a real deadline.
func (loopClock) WithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, d)
}

// Sleep waits on a real timer, or until the context ends.
func (loopClock) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// loopRequest is what the loopback server saw of one request.
type loopRequest struct {
	auth string
	tls  bool
}

// loopServer is a real HTTPS server on the loopback address, with a certificate for the documentation host. It records
// each request it receives.
type loopServer struct {
	srv   *httptest.Server
	roots *x509.CertPool
	port  string

	mu   sync.Mutex
	reqs []loopRequest
}

// count returns how many requests the server received.
func (lb *loopServer) count() int {
	return len(lb.received())
}

// received returns a copy of the requests the server received.
func (lb *loopServer) received() []loopRequest {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	return append([]loopRequest(nil), lb.reqs...)
}

// loopCertificate makes a self-signed certificate for the documentation host and the loopback address.
func loopCertificate() (tls.Certificate, *x509.CertPool, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: loopHost},
		DNSNames:     []string{loopHost},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool, nil
}

// startLoopServer starts an HTTPS server on 127.0.0.1 that records each request and then calls the handler.
func startLoopServer(handler http.HandlerFunc) (*loopServer, error) {
	cert, roots, err := loopCertificate()
	if err != nil {
		return nil, err
	}
	loopback := &loopServer{roots: roots}
	loopback.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) //nolint:errcheck // a body cut short does not change what is recorded
		loopback.mu.Lock()
		loopback.reqs = append(loopback.reqs, loopRequest{auth: r.Header.Get("Authorization"), tls: r.TLS != nil})
		loopback.mu.Unlock()
		handler(w, r)
	}))
	loopback.srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	loopback.srv.StartTLS()
	loopback.port = loopback.srv.Listener.Addr().String()
	return loopback, nil
}

// network returns the network of a scenario: the documentation host resolves to the given address, and a dial to the
// checked loopback address on the standard port reaches the test server.
func (lb *loopServer) network(answer string) engine.Network {
	return engine.Network{
		Lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
			if host != loopHost {
				return nil, errors.New("the test resolver knows only the documentation host")
			}
			return []netip.Addr{netip.MustParseAddr(answer)}, nil
		},
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != "127.0.0.1:443" {
				return nil, errors.New("the test dialer reaches only the checked loopback address")
			}
			var d net.Dialer
			return d.DialContext(ctx, network, lb.port)
		},
	}
}

// loopEngine builds an engine for the spec over the network, with the given roots and options.
func loopEngine(
	model *spec.Spec, network engine.Network, roots *x509.CertPool, opts ...engine.Option,
) (*engine.Engine, error) {
	source, err := loopSource()
	if err != nil {
		return nil, err
	}
	eng, err := engine.New(model, source, engine.Ports{
		Credentials: loopCredentials{},
		Clock:       loopClock{},
		Network:     network,
		Roots:       roots,
	}, opts...)
	if err != nil {
		return nil, fmt.Errorf("build the engine: %w", err)
	}
	return eng, nil
}
