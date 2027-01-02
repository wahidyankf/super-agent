package outlineseam

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// detReader is a deterministic io.Reader for test key material. Its bytes are the SHA-256 of a counter, so a test that
// makes a key gets the same bytes each run and reads no random source.
type detReader struct{ n uint64 }

// Read fills p with the next bytes of the counter stream.
func (r *detReader) Read(buf []byte) (int, error) {
	for filled := 0; filled < len(buf); {
		var counter [8]byte
		binary.BigEndian.PutUint64(counter[:], r.n)
		r.n++
		sum := sha256.Sum256(counter[:])
		filled += copy(buf[filled:], sum[:])
	}
	return len(buf), nil
}

func testCAPEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), &detReader{})
	if err != nil {
		t.Fatalf("generate a test key: %v", err)
	}
	der, err := x509.CreateCertificate(&detReader{}, &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "stub"},
	}, &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "stub"},
	}, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create a test certificate: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// TestClientFromPEMTrustsOnlyTheCAWithoutAProxyOrRedirect checks the success path: the client trusts the certificate of
// the CA bytes, uses no proxy, requires TLS 1.2 or later, and refuses redirects.
func TestClientFromPEMTrustsOnlyTheCAWithoutAProxyOrRedirect(t *testing.T) {
	t.Parallel()
	client, err := ClientFromPEM(testCAPEM(t))
	if err != nil {
		t.Fatalf("ClientFromPEM error = %v, want nil", err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil || transport.TLSClientConfig == nil {
		t.Fatalf("transport = %#v, want a transport with no proxy and a TLS configuration", client.Transport)
	}
	if transport.TLSClientConfig.RootCAs == nil || transport.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("TLS configuration = %+v, want the CA pool and TLS 1.2", transport.TLSClientConfig)
	}
	if client.CheckRedirect == nil {
		t.Fatal("client follows redirects")
	}
}

// TestClientFromPEMRefusesBytesWithNoCertificate checks that a CA file with no PEM certificate is refused, and that the
// refusal names the variable only.
func TestClientFromPEMRefusesBytesWithNoCertificate(t *testing.T) {
	t.Parallel()
	client, err := ClientFromPEM([]byte("not a certificate"))
	if client != nil || !errors.Is(err, errSeamNoCertificate) {
		t.Fatalf("ClientFromPEM = %v, %v; want no client and the no-certificate refusal", client, err)
	}
	if err.Error() != "RETRIEVER_OUTLINE_TEST_CA_FILE holds no PEM certificate" {
		t.Fatalf("refusal = %q, want the variable and no path", err.Error())
	}
}

// TestCheckBaseURLRefusesABaseThatIsNotAnHTTPSOrigin checks the setup guard on its own: an HTTPS URL with a host
// and no user information passes, and any other scheme, a missing host, or user information fails.
func TestCheckBaseURLRefusesABaseThatIsNotAnHTTPSOrigin(t *testing.T) {
	t.Parallel()
	if err := CheckBaseURL("https://127.0.0.1:8443"); err != nil {
		t.Fatalf("CheckBaseURL(https) = %v, want nil", err)
	}
	for _, base := range []string{"http://127.0.0.1:8443", "://no-scheme", "https://", "https://reader@127.0.0.1:8443"} {
		t.Run(base, func(t *testing.T) {
			t.Parallel()
			if err := CheckBaseURL(base); err == nil {
				t.Fatalf("CheckBaseURL(%q) = nil, want an error", base)
			}
		})
	}
	if err := CheckBaseURL("http://127.0.0.1:8443"); !errors.Is(err, contract.ErrHTTPSRequired) {
		t.Fatalf("CheckBaseURL(http) = %v, want ErrHTTPSRequired", err)
	}
}

// TestClientRefusesARedirect checks that the redirect rule returns the last reply instead of following it.
func TestClientRefusesARedirect(t *testing.T) {
	t.Parallel()
	if err := refuseRedirects(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("refuseRedirects = %v, want http.ErrUseLastResponse", err)
	}
}
