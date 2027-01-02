package wiring

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/jiraseam"
	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/outlineseam"
)

// seamTestKinds lists the kinds that have a test seam, in the order the adapter checks them.
//
//nolint:gochecknoglobals // a read-only list; nothing assigns it after package load.
var seamTestKinds = []contract.SourceKind{contract.KindOutline, contract.KindKiwi, contract.KindJira}

// testEnv returns the adapter's environment over a fake lookup, the value the composition root passes inward.
func testEnv(get func(string) string) oshost.Environment {
	return oshost.EnvironmentOf(get)
}

// seamsFromEnv returns the seam set that the composition root builds from an environment lookup.
func seamsFromEnv(get func(string) string) (seamSet, error) {
	return seamSetOf(oshost.EnvironmentOf(get).Seams())
}

// lookupOfValues returns a lookup over the given variables, and reads every other name as unset.
func lookupOfValues(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// TestSeamChecksRunInTheAdapterOrder pins the order of the startup checks. The first refusal in the order is the error:
// an earlier seam's CA refusal comes before a later seam's base refusal, and an earlier seam's base refusal comes before
// a later seam's CA refusal.
func TestSeamChecksRunInTheAdapterOrder(t *testing.T) {
	t.Parallel()
	garbage := func(string) ([]byte, error) { return []byte("not a certificate"), nil }
	kiwiHTTP := fmt.Sprintf("RETRIEVER_KIWI_TEST_BASE_URL must be an https URL: %v", contract.ErrHTTPSRequired)
	cases := []struct {
		name   string
		values map[string]string
		want   string
	}{
		{
			name: "an Outline CA refusal comes before a later Kiwi base refusal",
			values: map[string]string{
				"RETRIEVER_OUTLINE_TEST_BASE_URL": "https://127.0.0.1:9443", "RETRIEVER_OUTLINE_TEST_CA_FILE": "/ca.pem",
				"RETRIEVER_KIWI_TEST_BASE_URL": "http://127.0.0.1:9443", "RETRIEVER_KIWI_TEST_CA_FILE": "/ca.pem",
			},
			want: "RETRIEVER_OUTLINE_TEST_CA_FILE holds no PEM certificate",
		},
		{
			name: "an Outline base refusal comes before a later Kiwi CA refusal",
			values: map[string]string{
				"RETRIEVER_OUTLINE_TEST_BASE_URL": "https://127.0.0.1:9443",
				"RETRIEVER_KIWI_TEST_BASE_URL":    "https://127.0.0.1:9443", "RETRIEVER_KIWI_TEST_CA_FILE": "/ca.pem",
			},
			want: "RETRIEVER_OUTLINE_TEST_BASE_URL needs RETRIEVER_OUTLINE_TEST_CA_FILE",
		},
		{
			name:   "a Kiwi refusal is reported when the earlier seams are off",
			values: map[string]string{"RETRIEVER_KIWI_TEST_BASE_URL": "http://127.0.0.1:9443"},
			want:   kiwiHTTP,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			_, err := seamSetOf(oshost.EnvironmentWith(lookupOfValues(testCase.values), garbage).Seams())
			if err == nil || err.Error() != testCase.want {
				t.Fatalf("error = %v, want %q", err, testCase.want)
			}
		})
	}
}

// TestRunReadsEachCAFileOnce checks that the composition root reads a CA file once, at the startup read. The seams that
// the run uses come from that read, so the run reads no CA file again.
func TestRunReadsEachCAFileOnce(t *testing.T) {
	t.Parallel()
	pemBytes := seamTestCA(t)
	reads := 0
	env := oshost.EnvironmentWith(lookupOfValues(map[string]string{
		"RETRIEVER_OUTLINE_TEST_BASE_URL": "https://127.0.0.1:9443", "RETRIEVER_OUTLINE_TEST_CA_FILE": "/ca.pem",
	}), func(string) ([]byte, error) {
		reads++
		return pemBytes, nil
	})
	var stderr bytes.Buffer
	h := testHost()
	h.stderr = &stderr
	if status := runEnv([]string{"--version"}, env, h); status != 0 {
		t.Fatalf("runEnv status = %d, want 0: %s", status, stderr.String())
	}
	if reads != 1 {
		t.Fatalf("the CA file was read %d times, want once", reads)
	}
}

// TestSeamVariableNamesMatchTheSeamPackages pins the variable names of the startup read to the names that each seam package
// exports. A seam turned on with the package's own names must come back enabled, with its base address and timeout.
func TestSeamVariableNamesMatchTheSeamPackages(t *testing.T) {
	t.Parallel()
	const base = "https://127.0.0.1:9443"
	cases := []struct {
		kind                       contract.SourceKind
		baseEnv, caEnv, timeoutEnv string
	}{
		{contract.KindOutline, outlineseam.BaseURLEnv, outlineseam.CAFileEnv, outlineseam.TimeoutEnv},
		{contract.KindKiwi, kiwi.BaseURLEnv, kiwi.CAFileEnv, kiwi.TimeoutEnv},
		{contract.KindJira, jiraseam.BaseURLEnv, jiraseam.CAFileEnv, jiraseam.TimeoutEnv},
	}
	pemBytes := seamTestCA(t)
	for _, testCase := range cases {
		values := map[string]string{testCase.baseEnv: base, testCase.caEnv: "/ca.pem", testCase.timeoutEnv: "500ms"}
		env := oshost.EnvironmentWith(lookupOfValues(values), func(string) ([]byte, error) { return pemBytes, nil })
		found := false
		for _, res := range env.Seams() {
			if res.Kind != testCase.kind {
				continue
			}
			found = true
			if res.Err != nil || !res.Settings.Enabled || res.Settings.BaseURL != base || res.Settings.Timeout != 500*time.Millisecond {
				t.Fatalf("the %s seam did not read the package's names: %+v, err %v", testCase.kind, res.Settings, res.Err)
			}
		}
		if !found {
			t.Fatalf("the adapter has no result for the %s seam", testCase.kind)
		}
	}
}
