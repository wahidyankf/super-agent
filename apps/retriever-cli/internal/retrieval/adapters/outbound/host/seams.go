package host

import (
	"fmt"
	"net"
	"net/url"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// The names of the test seam variables. The rules below and the startup read name the same variables.
const (
	outlineBaseEnv    = "RETRIEVER_OUTLINE_TEST_BASE_URL"
	outlineCAFileEnv  = "RETRIEVER_OUTLINE_TEST_CA_FILE"
	outlineTimeoutEnv = "RETRIEVER_OUTLINE_TEST_TIMEOUT"
	kiwiBaseEnv       = "RETRIEVER_KIWI_TEST_BASE_URL"
	kiwiCAFileEnv     = "RETRIEVER_KIWI_TEST_CA_FILE"
	kiwiTimeoutEnv    = "RETRIEVER_KIWI_TEST_TIMEOUT"
	jiraBaseEnv       = "RETRIEVER_JIRA_TEST_BASE_URL"
	jiraCAFileEnv     = "RETRIEVER_JIRA_TEST_CA_FILE"
	jiraTimeoutEnv    = "RETRIEVER_JIRA_TEST_TIMEOUT"
)

// SeamSettings is the validated configuration of one test seam, as plain values. Enabled is false when no variable of
// the seam is set, and the other fields are then zero. CAPEM holds the bytes of the CA file. The seam's own package
// parses those bytes into a client, because only that package may name the certificate and transport packages.
type SeamSettings struct {
	Enabled bool
	BaseURL string
	CAPEM   []byte
	Timeout time.Duration
}

// SeamResult is the outcome of checking one test seam. Err is the refusal, or nil. The settings are valid only when Err
// is nil.
type SeamResult struct {
	Kind     contract.SourceKind
	Settings SeamSettings
	Err      error
}

// seamError is a refusal of one test seam. Its text names a variable, never a value.
type seamError struct{ text string }

// Error returns the refusal text.
func (e seamError) Error() string {
	return e.text
}

// seamRule holds the variable names and the wording of one test seam's refusals. The wording differs by kind, so each
// kind keeps the text it has always given.
type seamRule struct {
	kind       contract.SourceKind
	baseEnv    string
	caFileEnv  string
	timeoutEnv string
	// loopback is the end of the refusal of a base host that is not a loopback address.
	loopback string
	// httpsCause is wrapped into the refusal of a base that is not an https URL.
	httpsCause error
	// read is the refusal of a CA file that cannot be read.
	read func(readErr error) error
}

// seamOrder lists the test seams in the order the startup read checks them.
func seamOrder() []contract.SourceKind {
	return []contract.SourceKind{contract.KindOutline, contract.KindKiwi, contract.KindJira}
}

// rules returns the rule of each test seam.
func rules() map[contract.SourceKind]seamRule {
	return map[contract.SourceKind]seamRule{
		contract.KindOutline: outlineRule(),
		contract.KindKiwi:    kiwiRule(),
		contract.KindJira:    jiraRule(),
	}
}

// CheckSeam checks the variables of one test seam through the lookup, and reads its CA file through readFile only when the
// settings are valid. A kind with no test seam is refused, never reported as a seam that is off. The startup read runs the
// same check for each seam, in order. This export lets a behaviour test check one seam alone.
func CheckSeam(kind contract.SourceKind, lookup func(string) string, readFile func(string) ([]byte, error)) SeamResult {
	rule, ok := rules()[kind]
	if !ok {
		return SeamResult{Kind: kind, Err: seamError{text: fmt.Sprintf("no test seam for source kind %q", kind.String())}}
	}
	return rule.check(lookup, readFile)
}

// outlineRule is the rule of the Outline test seam.
func outlineRule() seamRule {
	return seamRule{
		kind:       contract.KindOutline,
		baseEnv:    outlineBaseEnv,
		caFileEnv:  outlineCAFileEnv,
		timeoutEnv: outlineTimeoutEnv,
		loopback:   "must name a loopback host",
		httpsCause: contract.ErrHTTPSRequired,
		read: func(error) error {
			return seamError{text: outlineCAFileEnv + " names a file that cannot be read"}
		},
	}
}

// kiwiRule is the rule of the Kiwi test seam. Like every seam, its unreadable-file refusal names the variable and no path.
func kiwiRule() seamRule {
	return seamRule{
		kind:       contract.KindKiwi,
		baseEnv:    kiwiBaseEnv,
		caFileEnv:  kiwiCAFileEnv,
		timeoutEnv: kiwiTimeoutEnv,
		loopback:   "must name a loopback host",
		httpsCause: contract.ErrHTTPSRequired,
		read: func(error) error {
			return seamError{text: kiwiCAFileEnv + " names a file that cannot be read"}
		},
	}
}

// jiraRule is the rule of the Jira test seam. Its loopback refusal names an IP address, and its https refusal carries the
// Jira kind.
func jiraRule() seamRule {
	return seamRule{
		kind:       contract.KindJira,
		baseEnv:    jiraBaseEnv,
		caFileEnv:  jiraCAFileEnv,
		timeoutEnv: jiraTimeoutEnv,
		loopback:   "must name a loopback IP address",
		httpsCause: contract.KindError{Kind: contract.KindJira, Err: contract.ErrHTTPSRequired},
		read: func(error) error {
			return seamError{text: jiraCAFileEnv + " names a file that cannot be read"}
		},
	}
}

// check validates the variables of one test seam, in the order the seams have always been checked. A base is required
// by the CA file and the timeout. The base URL is checked next, then the timeout, and the CA file is read last. A refused
// setting reads no file.
func (r seamRule) check(lookup func(string) string, readFile func(string) ([]byte, error)) SeamResult {
	result := SeamResult{Kind: r.kind}
	base := lookup(r.baseEnv)
	caFile := lookup(r.caFileEnv)
	timeoutText := lookup(r.timeoutEnv)
	if base == "" {
		result.Err = r.withoutBase(caFile, timeoutText)
		return result
	}
	if err := r.checkBase(base, caFile); err != nil {
		result.Err = err
		return result
	}
	timeout, err := r.parseTimeout(timeoutText)
	if err != nil {
		result.Err = err
		return result
	}
	pemBytes, readErr := readFile(caFile)
	if readErr != nil {
		result.Err = r.read(readErr)
		return result
	}
	result.Settings = SeamSettings{Enabled: true, BaseURL: base, CAPEM: pemBytes, Timeout: timeout}
	return result
}

// withoutBase refuses a CA file or a timeout that is set with no base URL. With neither set, the seam is off, and the
// refusal is nil.
func (r seamRule) withoutBase(caFile, timeoutText string) error {
	switch {
	case caFile != "":
		return seamError{text: r.caFileEnv + " needs " + r.baseEnv}
	case timeoutText != "":
		return seamError{text: r.timeoutEnv + " needs " + r.baseEnv}
	}
	return nil
}

// checkBase refuses a base URL that is not an https URL on a loopback IP address with no user information, and a seam
// that names no CA file.
func (r seamRule) checkBase(base, caFile string) error {
	parsed, err := url.Parse(base)
	switch {
	case err != nil:
		return seamError{text: r.baseEnv + " is not a valid URL"}
	case parsed.Scheme != "https":
		return fmt.Errorf("%s must be an https URL: %w", r.baseEnv, r.httpsCause)
	case parsed.User != nil:
		return seamError{text: r.baseEnv + " must not hold user information"}
	case !isLoopbackIP(parsed.Hostname()):
		return seamError{text: r.baseEnv + " " + r.loopback}
	case caFile == "":
		return seamError{text: r.baseEnv + " needs " + r.caFileEnv}
	}
	return nil
}

// parseTimeout reads the optional request timeout. An empty value is unset, so the seam keeps its default timeout,
// reported as zero. Any other value must be a positive Go duration.
func (r seamRule) parseTimeout(value string) (time.Duration, error) {
	if value == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, seamError{text: r.timeoutEnv + " must be a positive Go duration such as 500ms"}
	}
	return d, nil
}

// isLoopbackIP reports whether host is a loopback IP address. A name is never loopback, so the seam does not depend on how
// a name resolves on the machine.
func isLoopbackIP(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
