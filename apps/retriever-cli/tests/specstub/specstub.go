//go:build integration

// Package specstub is the loopback HTTPS form of the generic stub. It answers each request with the replay stub of the
// engine, so the canned exchanges of a connector spec drive an in-process test and a test over a real socket with the
// same replies. It opens a real loopback listener, so it is built only under the integration tag.
package specstub

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine/replay"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// Host is the DNS name of the stub. Its certificate is valid for this name and for the loopback address, so a client that
// checks the name of its endpoint accepts it.
const Host = "wiki.example.test"

// Server is a loopback HTTPS server of one spec's exchanges. Its Roots pool trusts its certificate.
type Server struct {
	// Roots is the certificate pool that trusts the server.
	Roots *x509.CertPool
	srv   *httptest.Server
	stub  *replay.Stub
	hits  atomic.Int32
}

// Start starts a server that answers the examples of model. It registers the shutdown with t, so the caller needs no
// cleanup. A model that the replay stub refuses fails the test.
func Start(tb testing.TB, model *spec.Spec) *Server {
	tb.Helper()
	stub, err := replay.New(model)
	if err != nil {
		tb.Fatalf("replay.New: %v", err)
	}
	cert, roots := certificate(tb)
	s := &Server{Roots: roots, stub: stub}
	s.srv = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	s.srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	s.srv.StartTLS()
	tb.Cleanup(s.srv.Close)
	return s
}

// Addr returns the loopback address and port the server listens on.
func (s *Server) Addr() string {
	return s.srv.Listener.Addr().String()
}

// Hits returns how many requests the server has received, including the ones it refused.
func (s *Server) Hits() int {
	return int(s.hits.Load())
}

// Sent returns every request the server has received, in order, with its method and body.
func (s *Server) Sent() []replay.Request {
	return s.stub.Requests()
}

// serve answers one request from the replay stub. A request with no exchange gets a 404, and the stub records it.
func (s *Server) serve(writer http.ResponseWriter, r *http.Request) {
	s.hits.Add(1)
	resp, err := s.stub.RoundTrip(r)
	if err != nil {
		http.Error(writer, "no canned exchange", http.StatusNotFound)
		return
	}
	defer resp.Body.Close() //nolint:errcheck // the replay body is in memory, so its Close cannot fail.
	for name, values := range resp.Header {
		for _, value := range values {
			writer.Header().Add(name, value)
		}
	}
	writer.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(writer, resp.Body) //nolint:errcheck // a client that hangs up mid-reply fails on its side; the stub has no one to tell.
}

// certificate makes a self-signed certificate for Host and the loopback address, and the pool that trusts it.
func certificate(tb testing.TB) (tls.Certificate, *x509.CertPool) {
	tb.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		tb.Fatalf("GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: Host},
		DNSNames:     []string{Host},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		tb.Fatalf("CreateCertificate: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		tb.Fatalf("ParseCertificate: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}
