package unit_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// deterministicReader feeds key generation from a counter, so the certificate is the same on every run.
type deterministicReader struct{ n byte }

// Read fills buf with a counter stream.
func (r *deterministicReader) Read(buf []byte) (int, error) {
	for i := range buf {
		r.n++
		buf[i] = r.n
	}
	return len(buf), nil
}

// trustedCertificatePEM returns a self-signed certificate in PEM form for a test to trust. It names no host and touches no network.
func trustedCertificatePEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), &deterministicReader{})
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "kiwi.example.test"},
		NotBefore:    time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC),
	}
	der, err := x509.CreateCertificate(&deterministicReader{}, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/test-seam.feature: A CA file with a valid certificate gives a client that trusts only that certificate and refuses redirects
func TestValidCAFileGivesClientThatTrustsOnlyThatCertificate(t *testing.T) {
	t.Parallel()

	client, err := kiwi.ClientFromPEM("https://127.0.0.1:9443", trustedCertificatePEM(t))
	if err != nil {
		t.Fatalf("ClientFromPEM: %v", err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig == nil || transport.TLSClientConfig.RootCAs == nil {
		t.Errorf("the client does not trust a certificate pool of its own")
	}
	if err := client.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("the client follows redirects: %v", err)
	}
}

// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/test-seam.feature: A CA file that holds no certificate is refused without showing its path
func TestCAFileWithNoCertificateIsRefusedWithoutItsPath(t *testing.T) {
	t.Parallel()

	client, err := kiwi.ClientFromPEM("https://127.0.0.1:9443", []byte("not a certificate"))
	if err == nil || client != nil {
		t.Fatal("a CA file with no certificate was accepted")
	}
	if strings.Contains(err.Error(), "/private/ca.pem") || !strings.Contains(err.Error(), kiwi.CAFileEnv) {
		t.Errorf("the refusal %q must name the variable and no path", err.Error())
	}
}

// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/test-seam.feature: A base address that is not an HTTPS loopback address is refused, even with a valid CA file
func TestRemoteBaseIsRefusedEvenWithAValidCAFile(t *testing.T) {
	t.Parallel()
	pemBytes := trustedCertificatePEM(t)
	for _, base := range []string{"https://example.test:9443", "https://198.51.100.5:9443", "https://localhost:9443"} {
		client, err := kiwi.ClientFromPEM(base, pemBytes)
		if client != nil || err == nil {
			t.Fatalf("ClientFromPEM(%q) = %v, %v; want a refusal", base, client, err)
		}
	}
}
