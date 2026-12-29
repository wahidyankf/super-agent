package kiwi

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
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

// errSeamNotLoopback refuses a base that does not name a loopback IP address. A host name is never loopback here.
var errSeamNotLoopback = errors.New(BaseURLEnv + " must name a loopback host")

// ClientFromPEM returns the client of the test seam for baseURL, built from the bytes of its CA file. The base must pass
// the seam's own rule, an HTTPS URL on a loopback IP address with no user information, so the client never reaches
// another host. The client trusts only the certificates in those bytes, uses no proxy, and follows no redirect. Bytes
// with no PEM certificate are refused.
func ClientFromPEM(baseURL string, pemBytes []byte) (*http.Client, error) {
	if err := checkSeamBase(baseURL); err != nil {
		return nil, err
	}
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

// checkSeamBase applies the seam's base rule: the connection base rule, then a loopback IP address.
func checkSeamBase(baseURL string) error {
	if err := CheckBaseURL(baseURL); err != nil {
		return err
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return errInvalidBaseURL
	}
	ip := net.ParseIP(parsed.Hostname())
	if ip == nil || !ip.IsLoopback() {
		return errSeamNotLoopback
	}
	return nil
}
