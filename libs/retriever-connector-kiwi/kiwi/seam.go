package kiwi

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/wahidyankf/super-agent/libs/retriever-contract/domain"
)

// BaseURLEnv names the environment variable that overrides the Kiwi base URL for tests. It is separate from the Outline
// seam, so one stub never receives another kind's key.
const BaseURLEnv = "RETRIEVER_KIWI_TEST_BASE_URL"

// CAFileEnv names the environment variable that gives the PEM CA file for an override base.
const CAFileEnv = "RETRIEVER_KIWI_TEST_CA_FILE"

// TimeoutEnv names the environment variable that bounds one request on the override base. It is a Go duration such as
// "500ms", and it needs BaseURLEnv.
const TimeoutEnv = "RETRIEVER_KIWI_TEST_TIMEOUT"

// Seam errors. Their text names a variable, never a value.
var (
	errSeamNeedsCAFile      = errors.New(BaseURLEnv + " needs " + CAFileEnv)
	errSeamNeedsBase        = errors.New(CAFileEnv + " needs " + BaseURLEnv)
	errSeamTimeoutNeedsBase = errors.New(TimeoutEnv + " needs " + BaseURLEnv)
	errSeamTimeoutInvalid   = errors.New(TimeoutEnv + " must be a positive Go duration such as 500ms")
	errSeamNotLoopback      = errors.New(BaseURLEnv + " must name a loopback host")
	errSeamUserInfo         = errors.New(BaseURLEnv + " must not hold user information")
	errSeamBaseNotParsed    = errors.New(BaseURLEnv + " is not a valid URL")
	errSeamNoCertificate    = errors.New(CAFileEnv + " holds no PEM certificate")
	errSeamCAUnreadable     = errors.New(CAFileEnv + " names a file that cannot be read")
)

// parseSeamTimeout reads the optional request timeout. An empty value is unset, and the caller then keeps the default
// timeout, reported as zero. Any other value must be a positive Go duration.
func parseSeamTimeout(value string) (time.Duration, error) {
	if value == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, errSeamTimeoutInvalid
	}
	return d, nil
}

// Seam is the loopback test seam that TestSeamFromEnvWithFiles reads. When Enabled is false, no seam variable was set, and the
// other fields are zero. Timeout is zero when TimeoutEnv is unset, which keeps the gateway's default request timeout.
type Seam struct {
	BaseURL string
	Client  *http.Client
	Timeout time.Duration
	Enabled bool
}

// TestSeamFromEnvWithFiles reads the loopback test seam through getenv. The composition root passes os.ReadFile for the CA file,
// so the real read lives there and not in this library. A unit test passes the certificate bytes from
// memory, so the seam reads no disk. Every rule is the same.
func TestSeamFromEnvWithFiles(getenv func(string) string, readFile func(string) ([]byte, error)) (Seam, error) {
	return seamFromEnv(getenv, readFile)
}

// seamFromEnv is the reader behind TestSeamFromEnvWithFiles, with the CA file read injected, so a unit test supplies the file's bytes or a fault.
func seamFromEnv(getenv func(string) string, readFile func(string) ([]byte, error)) (Seam, error) {
	base := getenv(BaseURLEnv)
	caFile := getenv(CAFileEnv)
	timeoutText := getenv(TimeoutEnv)
	if base == "" {
		return Seam{}, settingsWithoutBase(caFile, timeoutText)
	}
	if err := checkSeamBase(base, caFile); err != nil {
		return Seam{}, err
	}
	timeout, err := parseSeamTimeout(timeoutText)
	if err != nil {
		return Seam{}, err
	}
	client, err := seamClient(caFile, readFile)
	if err != nil {
		return Seam{}, err
	}
	return Seam{BaseURL: base, Client: client, Timeout: timeout, Enabled: true}, nil
}

// settingsWithoutBase refuses a CA file or a timeout set with no base URL. With neither set, the seam is off and the
// result is nil.
func settingsWithoutBase(caFile, timeoutText string) error {
	switch {
	case caFile != "":
		return errSeamNeedsBase
	case timeoutText != "":
		return errSeamTimeoutNeedsBase
	}
	return nil
}

// checkSeamBase checks the base URL of the seam: an https URL with no user information whose host is a loopback IP
// address. A base URL needs a CA file too.
func checkSeamBase(base, caFile string) error {
	parsed, parseErr := url.Parse(base)
	switch {
	case parseErr != nil:
		return errSeamBaseNotParsed
	case parsed.Scheme != "https":
		return fmt.Errorf("%s must be an https URL: %w", BaseURLEnv, domain.ErrHTTPSRequired)
	case parsed.User != nil:
		return errSeamUserInfo
	case !isLoopbackHost(parsed.Hostname()):
		return errSeamNotLoopback
	case caFile == "":
		return errSeamNeedsCAFile
	}
	return nil
}

// seamClient returns a client that trusts only the certificates of the CA file, follows no redirect, and uses no proxy.
func seamClient(caFile string, readFile func(string) ([]byte, error)) (*http.Client, error) {
	pemBytes, readErr := readFile(caFile)
	if readErr != nil {
		// The file's path is not repeated: it is a local path, and the error names the variable only.
		return nil, errSeamCAUnreadable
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

// isLoopbackHost reports whether host is a loopback IP address. A name is never loopback here, so the seam does not
// depend on how a name resolves on the machine.
func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
