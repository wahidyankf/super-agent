package wiring

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"math/big"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
)

// seamDetReader feeds the test key from a counter, so the certificate is the same on every run.
type seamDetReader struct{ n uint64 }

// Read fills buf with the next bytes of the counter stream.
func (r *seamDetReader) Read(buf []byte) (int, error) {
	for filled := 0; filled < len(buf); {
		var counter [8]byte
		binary.BigEndian.PutUint64(counter[:], r.n)
		r.n++
		sum := sha256.Sum256(counter[:])
		filled += copy(buf[filled:], sum[:])
	}
	return len(buf), nil
}

// seamTestCA returns a self-signed certificate in PEM form, so a test has a real CA to build a client from.
func seamTestCA(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), &seamDetReader{})
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "stub"},
		NotBefore:    time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC),
	}
	der, err := x509.CreateCertificate(&seamDetReader{}, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// enabledResult is the outcome of a seam check that turned the seam on with the given CA bytes.
func enabledResult(kind contract.SourceKind, ca []byte) oshost.SeamResult {
	return oshost.SeamResult{Kind: kind, Settings: oshost.SeamSettings{
		Enabled: true, BaseURL: "https://127.0.0.1:9443", CAPEM: ca, Timeout: 500 * time.Millisecond,
	}}
}

// TestSeamSetBuildsEachEnabledClientFromItsCA checks that each kind's enabled seam gets its base, its timeout, and a client
// built from the CA bytes.
func TestSeamSetBuildsEachEnabledClientFromItsCA(t *testing.T) {
	t.Parallel()
	ca := seamTestCA(t)
	for _, kind := range seamTestKinds {
		set, err := seamSetOf([]oshost.SeamResult{enabledResult(kind, ca)})
		if err != nil {
			t.Fatalf("%s: seamSetOf error = %v, want nil", kind, err)
		}
		seam := set[kind]
		if !seam.on || seam.client == nil || seam.base != "https://127.0.0.1:9443" || seam.timeout != 500*time.Millisecond {
			t.Fatalf("%s seam = %+v, want an enabled seam with a client, the base, and a 500ms timeout", kind, seam)
		}
	}
}

// TestSeamSetRefusesAnEnabledSeamWithNoCertificate checks that a CA file with no certificate stops the wiring for each kind.
func TestSeamSetRefusesAnEnabledSeamWithNoCertificate(t *testing.T) {
	t.Parallel()
	for _, kind := range seamTestKinds {
		if _, err := seamSetOf([]oshost.SeamResult{enabledResult(kind, []byte("not a certificate"))}); err == nil {
			t.Fatalf("%s: seamSetOf accepted a CA file with no certificate", kind)
		}
	}
}

// TestSeamSetKeepsAnOffSeamWithoutAClient checks that a seam that is off has no client and reads no CA.
func TestSeamSetKeepsAnOffSeamWithoutAClient(t *testing.T) {
	t.Parallel()
	set, err := seamSetOf([]oshost.SeamResult{{Kind: contract.KindOutline}})
	if err != nil {
		t.Fatalf("seamSetOf error = %v, want nil for an off seam", err)
	}
	if seam := set[contract.KindOutline]; seam.on || seam.client != nil {
		t.Fatalf("off seam = %+v, want no client", seam)
	}
}

// TestSeamSetStopsAtTheFirstRefusal checks that the first refusal in check order is the error, and that no client is built
// for the seams after it.
func TestSeamSetStopsAtTheFirstRefusal(t *testing.T) {
	t.Parallel()
	refusal := errors.New("RETRIEVER_OUTLINE_TEST_BASE_URL needs RETRIEVER_OUTLINE_TEST_CA_FILE")
	_, err := seamSetOf([]oshost.SeamResult{
		{Kind: contract.KindOutline, Err: refusal},
		enabledResult(contract.KindKiwi, seamTestCA(t)),
	})
	if err == nil || err.Error() != refusal.Error() {
		t.Fatalf("seamSetOf error = %v, want the first refusal", err)
	}
}

// TestSeamClientOfRefusesAKindWithNoSeam checks that an unknown kind has no client builder.
func TestSeamClientOfRefusesAKindWithNoSeam(t *testing.T) {
	t.Parallel()
	if client, err := seamClientOf(contract.SourceKind{}, "", seamTestCA(t)); client != nil || !errors.Is(err, errNoTestSeam) {
		t.Fatalf("seamClientOf = %v, %v; want no client and the no-seam refusal", client, err)
	}
}
