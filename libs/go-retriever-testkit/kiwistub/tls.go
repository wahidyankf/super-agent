package kiwistub

import (
	"bytes"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"time"
)

// caFileMode keeps the written CA file to its owner. maxRequestBytes is the most of a request body the stub reads.
const (
	caFileMode      = 0o600
	maxRequestBytes = 1 << 20
)

// CatalogHosts returns the endpoint hosts of the test catalogs. The adapter checks the TLS name of its source's endpoint, so
// the certificate of a started stub is valid for each of these names and for the loopback addresses.
func CatalogHosts() []string { return []string{"kiwi.example.test", "kiwi-archive.example.test"} }

// errNotStarted reports a call that needs a started TLS server.
var errNotStarted = errors.New("kiwistub: the stub is not started")

// errDropped is the transport failure of a Drop fault seen in process, as a closed connection is seen over TLS.
var errDropped = errors.New("kiwistub: the connection was dropped")

// WithListener sets the function that opens the listening socket of Start. The default is net.Listen, and Start asks it
// for the loopback address only. A test of another package passes a fake listener, so it runs a command without a socket.
func WithListener(listen func(network, address string) (net.Listener, error)) Option {
	return func(s *Stub) { s.sys.listen = listen }
}

// WithCertificateClock sets the clock that dates the certificate of Start, apart from the clock that stamps each request.
// A client that verifies at that clock then accepts the certificate, while the requests keep the stamps of WithClock.
// Without the option the certificate is dated by the clock of WithClock.
func WithCertificateClock(now func() time.Time) Option {
	return func(s *Stub) { s.certNow = now }
}

// makeCertificate returns a self-signed certificate valid for CatalogHosts and the loopback addresses, with its parsed
// leaf. Its validity starts an hour before the certificate clock and lasts a year. The certificate is its own trust
// root, so the leaf is the CA that a client trusts. The serial is fixed because the stub makes one certificate with its
// own key, and only that stub trusts it.
func (s *Stub) makeCertificate() (tls.Certificate, *x509.Certificate, error) {
	key, err := s.sys.genKey(elliptic.P256(), s.sys.random)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	dated := s.sys.now
	if s.certNow != nil {
		dated = s.certNow
	}
	now := dated()
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "kiwistub"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              CatalogHosts(),
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.IPv6loopback},
	}
	der, err := s.sys.sign(s.sys.random, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("parse the stub certificate: %w", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, leaf, nil
}

// WithRandom sets the entropy source of the TLS key and of the certificate signature. The default is crypto/rand. A unit
// test passes a fixed source, so the certificate it makes does not depend on real entropy.
func WithRandom(random io.Reader) Option {
	return func(s *Stub) { s.sys.random = random }
}

// Start serves the stub over TLS on a loopback port. The caller calls Close. It returns an error when the certificate
// cannot be made or the port cannot be opened.
func (s *Stub) Start() error {
	cert, leaf, err := s.makeCertificate()
	if err != nil {
		return fmt.Errorf("make the TLS certificate: %w", err)
	}
	listener, err := s.sys.listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen on loopback: %w", err)
	}
	server := &http.Server{ //nolint:gosec // G112: a loopback test server; a slow client is the test itself
		Handler:   s,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
	}
	s.server, s.leaf, s.url = server, leaf, "https://"+listener.Addr().String()
	go func() {
		// Serve returns when Close stops the server, or when the listener fails. A failed listener surfaces to the
		// client as a transport error, so the error is not kept here.
		_ = server.Serve(tls.NewListener(listener, server.TLSConfig)) //nolint:errcheck // Close ends Serve; a failed listener reaches the client as a transport error
	}()
	return nil
}

// URL returns the base URL of a started stub, such as https://127.0.0.1:43123.
func (s *Stub) URL() string {
	return s.url
}

// CAPEM returns the PEM certificate a client must trust to reach a started stub. It is nil before Start.
func (s *Stub) CAPEM() []byte {
	if s.leaf == nil {
		return nil
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.leaf.Raw})
}

// WriteCAFile writes the CA PEM to path, so a process can trust the stub.
func (s *Stub) WriteCAFile(path string) error {
	pemBytes := s.CAPEM()
	if pemBytes == nil {
		return errNotStarted
	}
	return s.sys.writeFile(path, pemBytes, caFileMode)
}

// Client returns an HTTP client that trusts the stub's certificate and uses no proxy. It is for tests that connect to a
// started stub; the adapter copies it and replaces its redirect policy.
func (s *Stub) Client() (*http.Client, error) {
	if s.leaf == nil {
		return nil, errNotStarted
	}
	pool := x509.NewCertPool()
	pool.AddCert(s.leaf)
	return &http.Client{Transport: &http.Transport{
		Proxy:           nil,
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}}, nil
}

// Close stops a started stub. It is a no-op for a stub that was never started.
func (s *Stub) Close() {
	if s.server != nil {
		_ = s.server.Close() //nolint:errcheck // Close reports nothing, so a failed close has no one to tell
	}
}

// ServeHTTP answers one request of the TLS server.
func (s *Stub) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(req.Body, maxRequestBytes)) //nolint:errcheck // a body cut short is answered as it reads
	s.begin()
	defer s.end()
	rep := s.answerWire(wire{
		verb: req.Method, path: req.URL.Path, host: req.Host, auth: req.Header.Get("Authorization"),
		contentType: req.Header.Get("Content-Type"), secure: req.TLS != nil, body: body,
	})
	if rep.hold {
		s.runHoldHook()
		<-req.Context().Done()
		return
	}
	if rep.drop {
		if hijacker, ok := writer.(http.Hijacker); ok {
			if conn, _, err := hijacker.Hijack(); err == nil {
				_ = conn.Close() //nolint:errcheck // the connection is dropped on purpose, and a failed close drops it too
			}
		}
		return
	}
	for key, values := range rep.header {
		for _, v := range values {
			writer.Header().Add(key, v)
		}
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(rep.status)
	_, _ = writer.Write(rep.body) //nolint:errcheck // the client sees a failed write as its own error
}

// RoundTripper returns a transport that answers in process, with no socket. Tests build the adapter's client from it, so
// the adapter's own checks run against the stub's replies.
func (s *Stub) RoundTripper() http.RoundTripper {
	return inProcess{s: s}
}

// inProcess is the in-process transport of a stub.
type inProcess struct {
	s *Stub
}

// RoundTrip answers one request. A request that the stub never answers ends when its context ends.
func (p inProcess) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body) //nolint:errcheck // a body cut short is answered as it reads
		_ = req.Body.Close()           //nolint:errcheck // the body is already read, so the close only frees it
	}
	p.s.begin()
	defer p.s.end()
	rep := p.s.answerWire(wire{
		verb: req.Method, path: req.URL.Path, host: req.Host, auth: req.Header.Get("Authorization"),
		contentType: req.Header.Get("Content-Type"), secure: req.URL.Scheme == "https", body: body,
	})
	if rep.hold {
		p.s.runHoldHook()
		<-req.Context().Done()
		return nil, req.Context().Err() //nolint:wrapcheck // the caller's own cancellation is returned as it is
	}
	if rep.drop {
		return nil, errDropped
	}
	header := rep.header
	if header == nil {
		header = http.Header{}
	}
	header.Set("Content-Type", "application/json")
	return &http.Response{
		Status:        http.StatusText(rep.status),
		StatusCode:    rep.status,
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader(rep.body)),
		ContentLength: int64(len(rep.body)),
		Request:       req,
	}, nil
}
