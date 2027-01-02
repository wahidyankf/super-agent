// Package outlineseam holds the client of the loopback test seam of an Outline source. The client trusts only the
// certificates of the seam's CA file, follows no redirect, and uses no proxy. The configuration adapter reads and checks
// the seam's variables, and it hands this package the plain settings, so this package reads no environment variable. It
// moved here from libs/retriever-connector-outline when pull request 17 retired that module's gateway.
package outlineseam

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// BaseURLEnv names the environment variable that overrides the Outline base URL for tests.
const BaseURLEnv = "RETRIEVER_OUTLINE_TEST_BASE_URL"

// CAFileEnv names the environment variable that gives the PEM CA file for an override base.
const CAFileEnv = "RETRIEVER_OUTLINE_TEST_CA_FILE"

// TimeoutEnv names the environment variable that bounds one request on the override base.
// It is a Go duration such as "500ms", and it needs BaseURLEnv.
const TimeoutEnv = "RETRIEVER_OUTLINE_TEST_TIMEOUT"

// errInvalidBaseURL reports a base URL that does not parse, has no host, or holds user information.
var errInvalidBaseURL = errors.New("invalid Outline base URL")

// errSeamNoCertificate refuses a CA file that holds no PEM certificate. Its text names a variable, never a value.
var errSeamNoCertificate = errors.New(CAFileEnv + " holds no PEM certificate")

// ClientFromPEM returns the client of the seam from the bytes of its CA file. The client trusts only the certificates
// in those bytes, uses no proxy, and follows no redirect. Bytes with no PEM certificate are refused.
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

// CheckBaseURL reports whether baseURL can be an Outline connection base: an HTTPS URL with a host and no user
// information. It returns ErrHTTPSRequired for any other scheme.
func CheckBaseURL(baseURL string) error {
	link, err := url.Parse(baseURL)
	switch {
	case err != nil:
		return errInvalidBaseURL
	case link.Scheme != "https":
		return contract.ErrHTTPSRequired
	case link.Host == "" || link.User != nil:
		return errInvalidBaseURL
	}
	return nil
}

// refuseRedirects stops the client at the first redirect, so the 3xx reply is read, not followed.
func refuseRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}
