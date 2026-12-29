package kiwi

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"testing"
	"time"
)

// selfSignedPEM returns a self-signed certificate in PEM form, so a test has a real certificate to trust. It names no
// host and touches no network.
func selfSignedPEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), &detReader{})
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "kiwi.example.test"},
		NotBefore:    time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC),
	}
	der, err := x509.CreateCertificate(&detReader{}, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// assertClientTrustsOnlyTheCA checks that the client has a trust pool of its own, uses no proxy, and follows no redirect.
func assertClientTrustsOnlyTheCA(t *testing.T, client *http.Client) {
	t.Helper()
	tr, ok := client.Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.RootCAs == nil || tr.Proxy != nil {
		t.Fatalf("the seam client has no trust pool of its own, or uses a proxy")
	}
	if client.CheckRedirect == nil {
		t.Fatalf("the seam client follows redirects")
	}
}

// TestClientFromPEMTrustsOnlyTheCAAndRefusesRedirects checks the success path of the client built from a CA file.
func TestClientFromPEMTrustsOnlyTheCAAndRefusesRedirects(t *testing.T) {
	t.Parallel()

	client, err := ClientFromPEM(selfSignedPEM(t))
	if err != nil {
		t.Fatalf("ClientFromPEM: %v", err)
	}
	assertClientTrustsOnlyTheCA(t, client)
	if err := client.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("the seam client follows redirects: %v", err)
	}
}

// TestClientFromPEMRefusesBytesWithNoCertificate checks that a CA file with no certificate is refused, and that the
// refusal names the variable only.
func TestClientFromPEMRefusesBytesWithNoCertificate(t *testing.T) {
	t.Parallel()

	client, err := ClientFromPEM([]byte("not a certificate"))
	if client != nil || !errors.Is(err, errSeamNoCertificate) {
		t.Fatalf("ClientFromPEM = %v, %v; want no client and the no-certificate refusal", client, err)
	}
	if err.Error() != "RETRIEVER_KIWI_TEST_CA_FILE holds no PEM certificate" {
		t.Fatalf("refusal = %q, want the variable and no path", err.Error())
	}
}
