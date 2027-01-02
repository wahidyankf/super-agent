// Package kiwi is the source adapter for one Kiwi TCMS server. It speaks JSON-RPC 2.0 over HTTPS to
// POST /json-rpc/, one request at a time with a delay between requests. It reads and, for three writes, changes test
// plans and test cases. It never prints, returns, or stores the API key outside a request, and it never retries a write
// after its outcome could be unknown.
package kiwi

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

const (
	// endpointPath is the one path the adapter calls. A reply or an argument never changes it.
	endpointPath    = "/json-rpc/"
	maxRetries      = 3
	maxRetryAfter   = 60 // seconds
	defaultMinDelay = 100 * time.Millisecond
	defaultTimeout  = 30 * time.Second
	maxBodyBytes    = 10 << 20
	// planCap is the most plans one product tree reads. More plans are refused before any case is read.
	planCap = 200
)

// errInvalidBaseURL reports a base URL that does not parse, has no host, or holds user information.
var errInvalidBaseURL = errors.New("invalid Kiwi base URL")

// errMethodNotAllowed reports a method outside the closed allowlist. The adapter's own methods pass only allowed names,
// so a caller never sees it.
var errMethodNotAllowed = errors.New("kiwi method is not allowed")

// Gateway implements the Kiwi source over one source. It holds the credentials port, never the key itself, and reads the
// key for each request. host is the host of the source's endpoint: it is the Host header of every request and the TLS
// name the server certificate must match, so the key never goes to another host.
type Gateway struct {
	base       string
	host       string
	endpoint   string
	client     *http.Client
	creds      ports.Credentials
	credential contract.CredentialRef
	minDelay   time.Duration
	timeout    time.Duration
	now        func() time.Time
	sleep      func(context.Context, time.Duration) error
	limit      func(context.Context, time.Duration) (context.Context, context.CancelFunc)

	// mu serializes calls, so one request is in flight at a time, and a Retry-After wait holds it too. lastEnd is the end
	// of the previous request. nextID numbers the JSON-RPC requests of this gateway.
	mu      sync.Mutex
	lastEnd time.Time
	hasLast bool
	nextID  int64

	// lookups caches the small static tables that name categories, priorities, and statuses.
	lookupMu sync.Mutex
	lookups  *lookupTables
}

// Option tunes a Gateway. Tests use the options to replace the clock and the waits.
type Option func(*Gateway)

// WithMinDelay sets the least time between the end of one request and the start of the next.
func WithMinDelay(d time.Duration) Option {
	return func(g *Gateway) { g.minDelay = d }
}

// WithTimeout sets the time limit of one request. It must be positive.
func WithTimeout(d time.Duration) Option {
	return func(g *Gateway) { g.timeout = d }
}

// WithClock sets the clock that stamps request ends for the pacing rule.
func WithClock(now func() time.Time) Option {
	return func(g *Gateway) { g.now = now }
}

// WithSleep sets the wait used for pacing and for Retry-After. The default honours the context.
func WithSleep(sleep func(context.Context, time.Duration) error) Option {
	return func(g *Gateway) { g.sleep = sleep }
}

// WithLimit sets the function that starts the time limit of each request. The default is context.WithTimeout, which runs
// on the real clock. A test passes a limit on its own clock.
func WithLimit(limit func(context.Context, time.Duration) (context.Context, context.CancelFunc)) Option {
	return func(g *Gateway) { g.limit = limit }
}

// New returns a gateway for the endpoint of src. Its transport never reads proxy settings from the environment, so the
// key goes straight to the endpoint host of the source.
func New(src contract.Source, creds ports.Credentials, opts ...Option) *Gateway {
	return build(src, src.Endpoint().String(), &http.Client{Transport: productionTransport()}, creds, opts)
}

// The timeouts of a transport built from no default, the same as those of the standard default transport.
const (
	dialTimeout         = 30 * time.Second
	dialKeepAlive       = 30 * time.Second
	tlsHandshakeTimeout = 10 * time.Second
	idleConnTimeout     = 90 * time.Second
)

// productionTransport copies the process default transport and turns its proxy lookup off. The copy keeps the default
// dial, TLS, and idle timeouts, and the shared default is unchanged.
func productionTransport() *http.Transport {
	return transportFrom(http.DefaultTransport)
}

// transportFrom copies base, an HTTP transport, with no proxy lookup. A base that is not an *http.Transport has no
// settings to copy, so the transport is built from the same timeouts as the standard default. A unit test passes its
// own base, so it never replaces the process default.
func transportFrom(base http.RoundTripper) *http.Transport {
	if def, ok := base.(*http.Transport); ok {
		tr := def.Clone()
		tr.Proxy = nil
		return tr
	}
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: dialTimeout, KeepAlive: dialKeepAlive}).DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		IdleConnTimeout:       idleConnTimeout,
		ExpectContinueTimeout: time.Second,
	}
}

// NewWithBase returns a gateway for src that connects to connectBase, which must be HTTPS. The Host header and the TLS
// name still come from the endpoint of src, so the connection base is the only thing that changes. The client is copied,
// and its redirect policy is replaced so no redirect is followed.
func NewWithBase(src contract.Source, connectBase string, httpClient *http.Client, creds ports.Credentials, opts ...Option) (*Gateway, error) {
	if err := CheckBaseURL(connectBase); err != nil {
		return nil, err
	}
	return build(src, connectBase, httpClient, creds, opts), nil
}

// CheckBaseURL reports whether baseURL can be a Kiwi connection base: an HTTPS URL with a host and no user information.
// It returns ErrHTTPSRequired for any other scheme.
func CheckBaseURL(baseURL string) error {
	_, err := parseConnectBase(baseURL)
	return err
}

// parseConnectBase parses baseURL and applies the connection base rule of CheckBaseURL. A caller that needs the parsed
// URL uses this, so it does not parse the base twice.
func parseConnectBase(baseURL string) (*url.URL, error) {
	parsed, err := url.Parse(baseURL)
	switch {
	case err != nil:
		return nil, errInvalidBaseURL
	case parsed.Scheme != "https":
		return nil, contract.ErrHTTPSRequired
	case parsed.Host == "" || parsed.User != nil:
		return nil, errInvalidBaseURL
	}
	return parsed, nil
}

// build assembles a gateway for src with the safety defaults, then applies the options. The base is checked by the
// caller. The copy of the caller's client has no cookie jar and refuses every redirect, and its transport has no proxy
// and the endpoint host as the TLS name, so the certificate is checked against the source's own host even when the
// connection goes elsewhere.
func build(src contract.Source, base string, httpClient *http.Client, creds ports.Credentials, opts []Option) *Gateway {
	client := &http.Client{}
	if httpClient != nil {
		copied := *httpClient
		client = &copied
	}
	client.Jar = nil
	client.CheckRedirect = refuseRedirects
	host := src.Endpoint().Host()
	client.Transport = hardenTransport(client.Transport, host)
	gateway := &Gateway{
		base:       strings.TrimRight(base, "/"),
		host:       host,
		endpoint:   strings.TrimRight(src.Endpoint().String(), "/"),
		client:     client,
		creds:      creds,
		credential: src.Credential(),
		minDelay:   defaultMinDelay,
		timeout:    defaultTimeout,
		now:        time.Now, //nolint:forbidigo // the default clock of the gateway; the WithClock option replaces it
		sleep:      sleepContext,
		limit:      context.WithTimeout,
	}
	for _, opt := range opts {
		opt(gateway)
	}
	return gateway
}

// sleepContext waits for d or until ctx ends, whichever comes first.
func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d) //nolint:forbidigo // the default sleep of the gateway; the WithSleep option replaces it
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // a cancelled caller gets its own context error back, unchanged
	case <-timer.C:
		return nil
	}
}

// hardenTransport returns a copy of rt with no proxy lookup and with host as its TLS server name. The copy is made so the
// caller's transport is unchanged. A nil rt means a copy of the default transport. A round tripper that is not an
// *http.Transport has no proxy or TLS settings of its own, so it is returned as it is.
func hardenTransport(transport http.RoundTripper, host string) http.RoundTripper {
	if transport == nil {
		transport = productionTransport()
	}
	tr, ok := transport.(*http.Transport)
	if !ok {
		return transport
	}
	clone := tr.Clone()
	clone.Proxy = nil
	if clone.TLSClientConfig == nil {
		clone.TLSClientConfig = &tls.Config{ServerName: host}
	} else {
		clone.TLSClientConfig = clone.TLSClientConfig.Clone()
		clone.TLSClientConfig.ServerName = host
	}
	return clone
}

// refuseRedirects stops the client at the first redirect, so the 3xx reply is read, not followed.
func refuseRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}
