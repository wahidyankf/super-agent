//go:build integration || e2e

package outlineattach

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestGuardedDialDialsTheSourceHostOnARealLoopbackSocket checks the dial-time guard over a real socket. The source's own
// host is a loopback address that a test server listens on. It is dialled by name with the real dialer, with no lookup.
func TestGuardedDialDialsTheSourceHostOnARealLoopbackSocket(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	address := srv.Listener.Addr().String()

	lookup := &fakeLookup{}
	dialer := &net.Dialer{}
	store, err := New(testSource(t), fakeCreds{}, Options{Base: "https://" + address, Lookup: lookup.lookup, Dial: dialer.DialContext})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	conn, err := store.guardedDial(context.Background(), "tcp", address)
	if err != nil {
		t.Fatalf("guardedDial: %v; want a connection to the test server", err)
	}
	t.Cleanup(func() { _ = conn.Close() }) //nolint:errcheck // the test has the connection it needs; a failed close is not the check
	if lookup.calls != 0 {
		t.Fatalf("lookups = %d; want none for the source's own host", lookup.calls)
	}
}
