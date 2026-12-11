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
	"os"
	"strings"
	"testing"
	"time"

	"github.com/wahidyankf/super-agent/libs/retriever-contract/domain"
)

// seamSettings returns an environment that reads the three seam variables from values.
func seamSettings(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// failingRead is a CA file read that the test must never reach.
func failingRead(t *testing.T) func(string) ([]byte, error) {
	t.Helper()
	return func(string) ([]byte, error) {
		t.Error("the CA file was read when the settings should have been refused first")
		return nil, errScripted
	}
}

// selfSignedPEM returns one self-signed certificate in PEM form, so the seam has a real certificate to trust. It names no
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

// TestSeamSettingsAreRefusedBeforeTheCAFileIsRead checks each bad combination of the seam variables. Each is refused with
// its own rule, and the CA file is never read, so a bad setting never reaches a real path.
func TestSeamSettingsAreRefusedBeforeTheCAFileIsRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		values map[string]string
		want   error
	}{
		{name: "a CA file without a base is refused", values: map[string]string{CAFileEnv: "/ca.pem"}, want: errSeamNeedsBase},
		{name: "a timeout without a base is refused", values: map[string]string{TimeoutEnv: "1s"}, want: errSeamTimeoutNeedsBase},
		{name: "a base that does not parse is refused", values: map[string]string{BaseURLEnv: "https://[::1", CAFileEnv: "/ca.pem"}, want: errSeamBaseNotParsed},
		{name: "a plain HTTP base is refused", values: map[string]string{BaseURLEnv: "http://127.0.0.1:9443", CAFileEnv: "/ca.pem"}, want: domain.ErrHTTPSRequired},
		{name: "a base with user information is refused", values: map[string]string{BaseURLEnv: "https://user@127.0.0.1:9443", CAFileEnv: "/ca.pem"}, want: errSeamUserInfo},
		{name: "a base with a host name is refused", values: map[string]string{BaseURLEnv: "https://kiwi.example.test", CAFileEnv: "/ca.pem"}, want: errSeamNotLoopback},
		{name: "a base with no CA file is refused", values: map[string]string{BaseURLEnv: "https://127.0.0.1:9443"}, want: errSeamNeedsCAFile},
		{name: "a timeout that is not a duration is refused", values: map[string]string{BaseURLEnv: "https://127.0.0.1:9443", CAFileEnv: "/ca.pem", TimeoutEnv: "soon"}, want: errSeamTimeoutInvalid},
		{name: "a timeout of zero is refused", values: map[string]string{BaseURLEnv: "https://127.0.0.1:9443", CAFileEnv: "/ca.pem", TimeoutEnv: "0s"}, want: errSeamTimeoutInvalid},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := seamFromEnv(seamSettings(testCase.values), failingRead(t))
			if !errors.Is(err, testCase.want) {
				t.Fatalf("seamFromEnv error = %v, want %v", err, testCase.want)
			}
		})
	}
}

// TestSeamWithNoVariablesIsOff checks that an environment with no seam variable turns the seam off, and reads no file.
func TestSeamWithNoVariablesIsOff(t *testing.T) {
	t.Parallel()

	seam, err := seamFromEnv(seamSettings(nil), failingRead(t))
	if err != nil || seam.Enabled || seam.Client != nil {
		t.Fatalf("seamFromEnv = %+v, %v; want the seam off", seam, err)
	}
	seam, err = seamFromEnvNoRead(seamSettings(nil))
	if err != nil || seam.Enabled {
		t.Fatalf("TestSeamFromEnv = %+v, %v; want the seam off", seam, err)
	}
}

// TestSeamReadsTheCAFileIntoAClientThatTrustsOnlyIt checks the accepted setting: the base, the timeout, and a client whose
// transport trusts the file's certificate and whose redirects are refused.
func TestSeamReadsTheCAFileIntoAClientThatTrustsOnlyIt(t *testing.T) {
	t.Parallel()

	pemBytes := selfSignedPEM(t)
	values := map[string]string{
		BaseURLEnv: "https://127.0.0.1:9443",
		CAFileEnv:  "/ca.pem",
		TimeoutEnv: "500ms",
	}
	var readPath string
	seam, err := seamFromEnv(seamSettings(values), func(name string) ([]byte, error) {
		readPath = name
		return pemBytes, nil
	})
	if err != nil {
		t.Fatalf("seamFromEnv: %v", err)
	}
	if readPath != "/ca.pem" {
		t.Fatalf("the CA file read was %q, want /ca.pem", readPath)
	}
	if !seam.Enabled || seam.BaseURL != "https://127.0.0.1:9443" || seam.Timeout != 500*time.Millisecond {
		t.Fatalf("seam = %+v; want the base and the timeout", seam)
	}
	assertSeamClient(t, seam.Client)
}

// assertSeamClient fails the test unless the client has a trust pool of its own, no proxy, and a redirect policy.
func assertSeamClient(t *testing.T, client *http.Client) {
	t.Helper()
	tr, ok := client.Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.RootCAs == nil || tr.Proxy != nil {
		t.Fatalf("the seam client has no trust pool of its own, or uses a proxy")
	}
	if client.CheckRedirect == nil {
		t.Fatalf("the seam client follows redirects")
	}
}

// TestSeamRefusesACAFileThatCannotBeReadOrHoldsNoCertificate checks the two failures of the CA file. Neither names the
// file's path, so a local path never reaches an error.
func TestSeamRefusesACAFileThatCannotBeReadOrHoldsNoCertificate(t *testing.T) {
	t.Parallel()

	values := map[string]string{BaseURLEnv: "https://127.0.0.1:9443", CAFileEnv: "/private/ca.pem"}
	tests := []struct {
		name string
		read func(string) ([]byte, error)
		want error
	}{
		{name: "a CA file that cannot be read is refused", read: func(string) ([]byte, error) { return nil, errScripted }, want: errSeamCAUnreadable},
		{name: "a CA file with no certificate is refused", read: func(string) ([]byte, error) { return []byte("not a certificate"), nil }, want: errSeamNoCertificate},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := seamFromEnv(seamSettings(values), testCase.read)
			if !errors.Is(err, testCase.want) {
				t.Fatalf("seamFromEnv error = %v, want %v", err, testCase.want)
			}
			if err != nil && strings.Contains(err.Error(), "/private/ca.pem") {
				t.Fatalf("seamFromEnv error %q names the CA file path", err)
			}
		})
	}
}

// seamFromEnvNoRead reads the seam through getenv with a CA reader that always fails, so a unit test reads no file. A
// setting that reaches the CA read gets the failure and never touches the disk.
func seamFromEnvNoRead(getenv func(string) string) (Seam, error) {
	return TestSeamFromEnvWithFiles(getenv, func(string) ([]byte, error) { return nil, os.ErrNotExist })
}
