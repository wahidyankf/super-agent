//go:build integration

package kiwistub

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStubServesOverTLSAndWritesItsCA checks the started server: a TLS client that trusts the CA file gets the reply. It
// opens a real loopback listener and writes a file, so it is an integration test.
func TestStubServesOverTLSAndWritesItsCA(t *testing.T) {
	t.Parallel()

	stub := New(testKey, WithDataset(fixture()))
	if err := stub.WriteCAFile(filepath.Join(t.TempDir(), "ca.pem")); err == nil {
		t.Fatalf("WriteCAFile before Start returned no error")
	}
	if err := stub.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { stub.Close() })
	if !strings.HasPrefix(stub.URL(), "https://127.0.0.1:") {
		t.Fatalf("URL = %q, want a loopback HTTPS URL", stub.URL())
	}
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := stub.WriteCAFile(caFile); err != nil {
		t.Fatalf("WriteCAFile: %v", err)
	}
	if _, err := os.Stat(caFile); err != nil {
		t.Fatalf("CA file missing: %v", err)
	}
	status, raw := postProductFilterOverTLS(t, stub)
	if status != http.StatusOK || !strings.Contains(string(raw), "Example Portal") {
		t.Fatalf("TLS reply = %d %s", status, raw)
	}
}

// postProductFilterOverTLS sends a signed Product.filter to the started stub with its own client, and returns the
// status and the body of the reply.
func postProductFilterOverTLS(t *testing.T, stub *Stub) (int, []byte) {
	t.Helper()
	client, err := stub.Client()
	if err != nil {
		t.Fatalf("Client: %v", err)
	}
	body := `{"jsonrpc":"2.0","method":"Product.filter","params":{"query":{}},"id":7}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, stub.URL()+Endpoint, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build the request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+testKey)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("TLS POST: %v", err)
	}
	t.Cleanup(func() { closeReply(t, resp) })
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read the reply: %v", err)
	}
	return resp.StatusCode, raw
}
