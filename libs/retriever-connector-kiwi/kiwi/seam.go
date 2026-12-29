package kiwi

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
)

// BaseURLEnv names the environment variable that overrides the Kiwi base URL for tests. It is separate from the Outline
// seam, so one stub never receives another kind's key.
const BaseURLEnv = "RETRIEVER_KIWI_TEST_BASE_URL"

// CAFileEnv names the environment variable that gives the PEM CA file for an override base.
const CAFileEnv = "RETRIEVER_KIWI_TEST_CA_FILE"

// TimeoutEnv names the environment variable that bounds one request on the override base. It is a Go duration such as
// "500ms", and it needs BaseURLEnv.
const TimeoutEnv = "RETRIEVER_KIWI_TEST_TIMEOUT"

// errSeamNoCertificate refuses a CA file that holds no PEM certificate. Its text names a variable, never a value.
var errSeamNoCertificate = errors.New(CAFileEnv + " holds no PEM certificate")

// ClientFromPEM returns the client of the seam from the bytes of its CA file. The client trusts only the certificates in
// those bytes, uses no proxy, and follows no redirect. Bytes with no PEM certificate are refused.
func ClientFromPEM(pemBytes []byte) (*http.Client, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		return nil, errSeamNoCertificate
	}
	transport := &http.Transport{
		Proxy:           nil,
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}
	return &http.Client{Transport: transport, CheckRedirect: refuseRedirects}, nil
}
