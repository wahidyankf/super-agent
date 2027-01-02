package host

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// seamWording is the text that one kind's seam refuses with. Each kind keeps its own wording, so the test pins all three.
type seamWording struct {
	kind     contract.SourceKind
	base     string
	ca       string
	timeout  string
	loopback string
	https    string
	read     string
}

func outlineWording() seamWording {
	return seamWording{
		kind:     contract.KindOutline,
		base:     "RETRIEVER_OUTLINE_TEST_BASE_URL",
		ca:       "RETRIEVER_OUTLINE_TEST_CA_FILE",
		timeout:  "RETRIEVER_OUTLINE_TEST_TIMEOUT",
		loopback: "must name a loopback host",
		https:    "RETRIEVER_OUTLINE_TEST_BASE_URL must be an https URL: " + contract.ErrHTTPSRequired.Error(),
		read:     "RETRIEVER_OUTLINE_TEST_CA_FILE names a file that cannot be read",
	}
}

func jiraWording() seamWording {
	wrapped := contract.KindError{Kind: contract.KindJira, Err: contract.ErrHTTPSRequired}
	return seamWording{
		kind:     contract.KindJira,
		base:     "RETRIEVER_JIRA_TEST_BASE_URL",
		ca:       "RETRIEVER_JIRA_TEST_CA_FILE",
		timeout:  "RETRIEVER_JIRA_TEST_TIMEOUT",
		loopback: "must name a loopback IP address",
		https:    fmt.Sprintf("RETRIEVER_JIRA_TEST_BASE_URL must be an https URL: %v", wrapped),
		read:     "RETRIEVER_JIRA_TEST_CA_FILE names a file that cannot be read",
	}
}

func kiwiWording() seamWording {
	return seamWording{
		kind:     contract.KindKiwi,
		base:     "RETRIEVER_KIWI_TEST_BASE_URL",
		ca:       "RETRIEVER_KIWI_TEST_CA_FILE",
		timeout:  "RETRIEVER_KIWI_TEST_TIMEOUT",
		loopback: "must name a loopback host",
		https:    "RETRIEVER_KIWI_TEST_BASE_URL must be an https URL: " + contract.ErrHTTPSRequired.Error(),
		read:     "RETRIEVER_KIWI_TEST_CA_FILE names a file that cannot be read",
	}
}

// allWordings lists the three seams in the order the startup read checks them.
func allWordings() []seamWording {
	return []seamWording{outlineWording(), kiwiWording(), jiraWording()}
}

const pemBytes = "-----BEGIN CERTIFICATE-----\nZmFrZQ==\n-----END CERTIFICATE-----\n"

// fakeFile is a CA file reader that counts its calls and answers with the bytes or the fault given.
type fakeFile struct {
	calls int
	err   error
}

func (f *fakeFile) read(string) ([]byte, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return []byte(pemBytes), nil
}

// seamCase is one set of variables for one kind, with the refusal it must get and whether the CA file is read.
type seamCase struct {
	name    string
	vars    func(wording seamWording) map[string]string
	want    func(wording seamWording) string // empty means no refusal
	reads   bool
	enabled bool
	fault   error
}

func baseOnly(wording seamWording) map[string]string {
	return map[string]string{wording.base: "https://127.0.0.1:9443"}
}

// seamCases lists the variable sets that every seam is checked against.
func seamCases() []seamCase {
	return []seamCase{
		{name: "no variable set is off", vars: func(seamWording) map[string]string { return nil }},
		{name: "a CA file without a base", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.ca: "/x/ca.pem"}
		}, want: func(wording seamWording) string { return wording.ca + " needs " + wording.base }},
		{name: "a timeout without a base", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.timeout: "1s"}
		}, want: func(wording seamWording) string { return wording.timeout + " needs " + wording.base }},
		{name: "a plain HTTP base", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "http://127.0.0.1:9443", wording.ca: "/x/ca.pem"}
		}, want: func(wording seamWording) string { return wording.https }},
		{name: "a base with user information", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "https://user@127.0.0.1:9443", wording.ca: "/x/ca.pem"}
		}, want: func(wording seamWording) string { return wording.base + " must not hold user information" }},
		{name: "a base that does not parse", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "https://[::1", wording.ca: "/x/ca.pem"}
		}, want: func(wording seamWording) string { return wording.base + " is not a valid URL" }},
		{name: "a host name that is not loopback", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "https://example.test:9443", wording.ca: "/x/ca.pem"}
		}, want: func(wording seamWording) string { return wording.base + " " + wording.loopback }},
		{name: "the localhost name", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "https://localhost:9443", wording.ca: "/x/ca.pem"}
		}, want: func(wording seamWording) string { return wording.base + " " + wording.loopback }},
		{name: "a public IPv4 address", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "https://198.51.100.5:8443", wording.ca: "/x/ca.pem"}
		}, want: func(wording seamWording) string { return wording.base + " " + wording.loopback }},
		{name: "a base without a CA file", vars: baseOnly, want: func(wording seamWording) string {
			return wording.base + " needs " + wording.ca
		}},
		{name: "a timeout that is not a duration", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "https://127.0.0.1:9443", wording.ca: "/x/ca.pem", wording.timeout: "1x"}
		}, want: func(wording seamWording) string {
			return wording.timeout + " must be a positive Go duration such as 500ms"
		}},
		{name: "a timeout of zero", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "https://127.0.0.1:9443", wording.ca: "/x/ca.pem", wording.timeout: "0s"}
		}, want: func(wording seamWording) string {
			return wording.timeout + " must be a positive Go duration such as 500ms"
		}},
		{name: "the base is checked before the timeout", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "http://127.0.0.1:9443", wording.ca: "/x/ca.pem", wording.timeout: "1x"}
		}, want: func(wording seamWording) string { return wording.https }},
		{
			name: "an unreadable CA file", vars: func(wording seamWording) map[string]string {
				return map[string]string{wording.base: "https://127.0.0.1:9443", wording.ca: "/x/ca.pem"}
			}, want: func(wording seamWording) string { return wording.read }, reads: true,
			fault: errors.New("open /x/ca.pem: no such file"),
		},
		{name: "a valid IPv4 base with a timeout", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "https://127.0.0.1:9443", wording.ca: "/x/ca.pem", wording.timeout: "500ms"}
		}, reads: true, enabled: true},
		{name: "a valid IPv6 base without a timeout", vars: func(wording seamWording) map[string]string {
			return map[string]string{wording.base: "https://[::1]:9443", wording.ca: "/x/ca.pem"}
		}, reads: true, enabled: true},
	}
}

// checkSeamCase runs one variable set against one kind and checks the refusal, the CA reads, and the enabled state.
func checkSeamCase(t *testing.T, wording seamWording, scenario seamCase) {
	t.Helper()
	files := &fakeFile{err: scenario.fault}
	res := rules()[wording.kind].check(lookupOf(scenario.vars(wording)), files.read)
	want := ""
	if scenario.want != nil {
		want = scenario.want(wording)
	}
	if want == "" && res.Err != nil {
		t.Fatalf("refused with %v, want no refusal", res.Err)
	}
	if want != "" && (res.Err == nil || res.Err.Error() != want) {
		t.Fatalf("error = %v, want %q", res.Err, want)
	}
	if (files.calls > 0) != scenario.reads {
		t.Fatalf("CA file read %d times, want read=%v", files.calls, scenario.reads)
	}
	if res.Settings.Enabled != scenario.enabled {
		t.Fatalf("enabled = %v, want %v", res.Settings.Enabled, scenario.enabled)
	}
	if res.Kind != wording.kind {
		t.Fatalf("kind = %v, want %v", res.Kind, wording.kind)
	}
}

// TestSeamSettingsRefusesEachDefectWithItsKindsWording checks every refusal of the three seams, in the order the startup
// read checks them, with the wording that each kind has always given.
func TestSeamSettingsRefusesEachDefectWithItsKindsWording(t *testing.T) {
	t.Parallel()
	for _, wording := range allWordings() {
		for _, scenario := range seamCases() {
			t.Run(fmt.Sprintf("%s %s", wording.kind, scenario.name), func(t *testing.T) {
				t.Parallel()
				checkSeamCase(t, wording, scenario)
			})
		}
	}
}

// TestSeamSettingsCarryTheValidatedValues checks that a valid seam hands its base, its CA bytes, and its timeout on.
func TestSeamSettingsCarryTheValidatedValues(t *testing.T) {
	t.Parallel()
	wording := outlineWording()
	files := &fakeFile{}
	res := rules()[wording.kind].check(lookupOf(map[string]string{
		wording.base: "https://127.0.0.1:9443", wording.ca: "/x/ca.pem", wording.timeout: "500ms",
	}), files.read)
	if res.Err != nil {
		t.Fatalf("valid seam refused: %v", res.Err)
	}
	if res.Settings.BaseURL != "https://127.0.0.1:9443" || res.Settings.Timeout != 500*time.Millisecond {
		t.Fatalf("settings = %+v, want the base and a 500ms timeout", res.Settings)
	}
	if string(res.Settings.CAPEM) != pemBytes {
		t.Fatalf("CA bytes = %q, want the file's bytes", res.Settings.CAPEM)
	}
}

// TestEnvironmentChecksSeamsInOrderAndStopsAtTheFirstRefusal checks that the seams after a refused one are not read.
func TestEnvironmentChecksSeamsInOrderAndStopsAtTheFirstRefusal(t *testing.T) {
	t.Parallel()
	files := &fakeFile{}
	env := environmentFrom(lookupOf(map[string]string{
		"RETRIEVER_OUTLINE_TEST_BASE_URL": "https://127.0.0.1:9443",
		"RETRIEVER_OUTLINE_TEST_CA_FILE":  "/x/ca.pem",
		"RETRIEVER_KIWI_TEST_CA_FILE":     "/x/kiwi.pem",
		"RETRIEVER_JIRA_TEST_BASE_URL":    "https://127.0.0.1:9443",
	}), files.read)
	seams := env.Seams()
	if len(seams) != 2 {
		t.Fatalf("got %d seam results, want 2: outline, then the Kiwi refusal", len(seams))
	}
	if seams[0].Kind != contract.KindOutline || seams[0].Err != nil || !seams[0].Settings.Enabled {
		t.Fatalf("first seam = %+v, want a valid Outline seam", seams[0])
	}
	if seams[1].Kind != contract.KindKiwi || seams[1].Err == nil {
		t.Fatalf("second seam = %+v, want the Kiwi refusal", seams[1])
	}
	if files.calls != 1 {
		t.Fatalf("CA files read %d times, want 1: the Jira seam is never checked", files.calls)
	}
}

// TestCheckSeamRefusesAKindWithNoSeamWithItsNameOnly checks that a registered kind with no test seam is refused, not reported
// as a seam that is off. The refusal names the kind and never a value or a path, and no CA file is read.
func TestCheckSeamRefusesAKindWithNoSeamWithItsNameOnly(t *testing.T) {
	t.Parallel()
	set, err := contract.NewKindSet(contract.KindDefinition{Name: "extra-wiki", Display: "", UsesIdentity: false})
	if err != nil {
		t.Fatalf("NewKindSet: %v", err)
	}
	kind, err := set.Kind("extra-wiki")
	if err != nil {
		t.Fatalf("Kind: %v", err)
	}
	files := &fakeFile{}
	res := CheckSeam(kind, lookupOf(map[string]string{}), files.read)
	if res.Err == nil || res.Err.Error() != `no test seam for source kind "extra-wiki"` {
		t.Fatalf("error = %v, want the kind refusal", res.Err)
	}
	if res.Settings.Enabled || files.calls != 0 || res.Kind != kind {
		t.Fatalf("result = %+v with %d CA reads, want no settings, no read, and the kind", res, files.calls)
	}
}

// TestUnreadableCAFileNamesNoPathForEveryKind checks that no seam's unreadable CA file names a path, since a path can
// carry a home directory or a private location into an error message. Each kind gives the Kiwi wording.
func TestUnreadableCAFileNamesNoPathForEveryKind(t *testing.T) {
	t.Parallel()
	for _, wording := range allWordings() {
		res := rules()[wording.kind].check(lookupOf(map[string]string{wording.base: "https://127.0.0.1:9443", wording.ca: "/x/ca.pem"}),
			(&fakeFile{err: errors.New("open /x/ca.pem: no such file")}).read)
		if res.Err == nil || res.Err.Error() != wording.read {
			t.Fatalf("%s: error = %v, want %q", wording.kind, res.Err, wording.read)
		}
		if strings.Contains(res.Err.Error(), "/x/ca.pem") {
			t.Fatalf("%s: the unreadable-file error names the path: %v", wording.kind, res.Err)
		}
	}
}
