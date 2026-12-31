//go:build integration

package integration_test

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/test-seam.feature: A CA file with a valid certificate gives a client that trusts only that certificate and refuses redirects
func TestValidCAFileGivesClientThatTrustsOnlyThatCertificate(t *testing.T) {
	t.Parallel()
	srv := serveKiwi(t, newStub(sampleDataset()), nil)
	path := filepath.Join(t.TempDir(), "ca.pem")
	must(t, os.WriteFile(path, srv.CA, 0o600))
	pemBytes, err := os.ReadFile(path)
	must(t, err)

	client, err := kiwi.ClientFromPEM(srv.Base, pemBytes)
	must(t, err)
	resp, err := client.Do(getRequest(t, srv.Base+kiwistub.Endpoint))
	if err != nil {
		t.Fatalf("the client did not reach the server over TLS: %v", err)
	}
	if err = resp.Body.Close(); err != nil {
		t.Errorf("close the reply: %v", err)
	}
	if err := client.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("the client follows redirects: %v", err)
	}
}

// getRequest returns a GET request for the URL, made with the test context.
func getRequest(t *testing.T, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	must(t, err)
	return req
}

// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/test-seam.feature: A CA file that holds no certificate is refused without showing its path
func TestCAFileWithNoCertificateIsRefusedWithoutItsPath(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "not-a-certificate.pem")
	must(t, os.WriteFile(path, []byte("not a certificate"), 0o600))
	pemBytes, err := os.ReadFile(path)
	must(t, err)

	client, err := kiwi.ClientFromPEM("https://127.0.0.1:9443", pemBytes)
	if err == nil || client != nil {
		t.Fatal("a CA file with no certificate was accepted")
	}
	if strings.Contains(err.Error(), path) {
		t.Errorf("the refusal %q shows the CA file path", err.Error())
	}
}

// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/test-seam.feature: A base address that is not an HTTPS loopback address is refused, even with a valid CA file
func TestRemoteBaseIsRefusedEvenWithAValidCAFile(t *testing.T) {
	t.Parallel()
	srv := serveKiwi(t, newStub(sampleDataset()), nil)
	path := filepath.Join(t.TempDir(), "ca.pem")
	must(t, os.WriteFile(path, srv.CA, 0o600))
	pemBytes, err := os.ReadFile(path)
	must(t, err)

	client, err := kiwi.ClientFromPEM("https://example.test:9443", pemBytes)
	if err == nil || client != nil {
		t.Fatal("a remote base was accepted with a valid CA file")
	}
}
