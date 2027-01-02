//go:build integration || e2e

package outlineattach

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// storageServer is a loopback server that answers the storage address of a test. It records the headers of each request, so a
// test can check that none carries a credential.
type storageServer struct {
	mu      sync.Mutex
	headers []http.Header
}

// newStorageServer starts the server and returns it with its port.
func newStorageServer(t *testing.T) (*storageServer, string) {
	t.Helper()
	srv := &storageServer{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.mu.Lock()
		srv.headers = append(srv.headers, r.Header.Clone())
		srv.mu.Unlock()
		_, _ = io.WriteString(w, "Synthetic attachment body") //nolint:errcheck // the client reads the body; a failed write shows as a failed download
	}))
	t.Cleanup(server.Close)
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatalf("SplitHostPort: %v", err)
	}
	return srv, port
}

// received returns the headers of each request the server received.
func (s *storageServer) received() []http.Header {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]http.Header(nil), s.headers...)
}

// loopbackOnly is the seam address check of a test: only a loopback address passes.
func loopbackOnly(addr netip.Addr) bool {
	return addr.IsLoopback()
}

// TestDownloadFetchesTheStorageHostOverARealLoopbackSocket checks the whole redirect path over a real socket: the storage name
// resolves to loopback through the test lookup, the seam accepts that address, and the bytes arrive with no credential.
func TestDownloadFetchesTheStorageHostOverARealLoopbackSocket(t *testing.T) {
	t.Parallel()

	srv, port := newStorageServer(t)
	api := &fakeTransport{handle: downloadHandler("http://"+storageHost+":"+port+"/files/synthetic.txt?signature="+storageSignature, nil)} //nolint:bodyclose // the store closes the reply it is given
	lookup := &fakeLookup{addrs: []netip.Addr{v4(127, 0, 0, 1)}}
	dialer := &net.Dialer{}
	store, err := New(testSource(t), fakeCreds{}, Options{
		Client: &http.Client{Transport: api}, Lookup: lookup.lookup,
		Dial: dialer.DialContext, Redirect: &RedirectSeam{AllowHTTP: true, AllowAddr: loopbackOnly},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	data, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t))
	if err != nil || string(data) != "Synthetic attachment body" {
		t.Fatalf("DownloadAttachment = %q, %v; want the synthetic bytes", data, err)
	}
	received := srv.received()
	if len(received) != 1 {
		t.Fatalf("storage requests = %d; want 1", len(received))
	}
	for name, values := range received[0] {
		for _, value := range values {
			if strings.Contains(value, testKey) || strings.EqualFold(name, "Authorization") || strings.EqualFold(name, "Cookie") {
				t.Fatalf("storage request carries header %s; want no credential", name)
			}
		}
	}
}

// TestDownloadRefusesTheStorageHostOnLoopbackWithoutTheSeam checks that the same name is refused when the seam does not accept
// loopback: the dial is never made, so the storage server sees no request.
func TestDownloadRefusesTheStorageHostOnLoopbackWithoutTheSeam(t *testing.T) {
	t.Parallel()

	srv, port := newStorageServer(t)
	api := &fakeTransport{handle: downloadHandler("http://"+storageHost+":"+port+"/files/synthetic.txt", nil)} //nolint:bodyclose // the store closes the reply it is given
	lookup := &fakeLookup{addrs: []netip.Addr{v4(127, 0, 0, 1)}}
	dialer := &net.Dialer{}
	store, err := New(testSource(t), fakeCreds{}, Options{
		Client: &http.Client{Transport: api}, Lookup: lookup.lookup,
		Dial: dialer.DialContext, Redirect: &RedirectSeam{AllowHTTP: true},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t)); err == nil {
		t.Fatal("DownloadAttachment succeeded; want a refusal of the loopback address")
	}
	if received := srv.received(); len(received) != 0 {
		t.Fatalf("storage requests = %d; want none", len(received))
	}
}

// TestDownloadIgnoresTheProxyEnvironment checks that the redirected request does not go through an HTTP proxy named in the
// environment. The proxy server sees no request, and the storage server answers the request itself.
// This test is not parallel, because t.Setenv cannot run in parallel.
func TestDownloadIgnoresTheProxyEnvironment(t *testing.T) {
	var proxyHits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxyHits.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("HTTPS_PROXY", proxy.URL)

	srv, port := newStorageServer(t)
	api := &fakeTransport{handle: downloadHandler("http://"+storageHost+":"+port+"/files/synthetic.txt", nil)} //nolint:bodyclose // the store closes the reply it is given
	lookup := &fakeLookup{addrs: []netip.Addr{v4(127, 0, 0, 1)}}
	dialer := &net.Dialer{}
	store, err := New(testSource(t), fakeCreds{}, Options{
		Client: &http.Client{Transport: api}, Lookup: lookup.lookup,
		Dial: dialer.DialContext, Redirect: &RedirectSeam{AllowHTTP: true, AllowAddr: loopbackOnly},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t)); err != nil {
		t.Fatalf("DownloadAttachment: %v", err)
	}
	if proxyHits.Load() != 0 || len(srv.received()) != 1 {
		t.Fatalf("proxy requests = %d, storage requests = %d; want 0 and 1", proxyHits.Load(), len(srv.received()))
	}
}

// TestDownloadVerifiesTheStorageCertificateName checks that the redirected HTTPS request verifies the certificate against the
// storage name. The test server's certificate does not name the storage host, so the handshake fails and no request reaches
// the server.
func TestDownloadVerifiesTheStorageCertificateName(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, "Synthetic attachment body") //nolint:errcheck // the client reads the body; a failed write shows as a failed download
	}))
	t.Cleanup(tlsSrv.Close)
	_, port, err := net.SplitHostPort(tlsSrv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("SplitHostPort: %v", err)
	}
	api := &fakeTransport{handle: downloadHandler("https://"+storageHost+":"+port+"/files/synthetic.txt", nil)} //nolint:bodyclose // the store closes the reply it is given
	lookup := &fakeLookup{addrs: []netip.Addr{v4(127, 0, 0, 1)}}
	dialer := &net.Dialer{}
	store, err := New(testSource(t), fakeCreds{}, Options{
		Client: &http.Client{Transport: api}, Lookup: lookup.lookup,
		Dial: dialer.DialContext, Redirect: &RedirectSeam{AllowAddr: loopbackOnly},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t)); err == nil || hits.Load() != 0 {
		t.Fatalf("error = %v, server requests = %d; want a failed handshake and no request", err, hits.Load())
	}
}
