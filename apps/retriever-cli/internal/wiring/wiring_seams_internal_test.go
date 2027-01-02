package wiring

import (
	"errors"
	"io/fs"
	"net/http"
	"testing"
	"testing/fstest"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/configpaths"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/jiraseam"
)

// seamSourceOf returns one source of the given kind and endpoint, built through the domain constructors. No file is read.
func seamSourceOf(t *testing.T, kind, endpoint, credential string) contract.Source {
	t.Helper()
	srcID, err := contract.NewSourceID(kind)
	if err != nil {
		t.Fatalf("NewSourceID: %v", err)
	}
	knd, err := contract.NewSourceKind(kind)
	if err != nil {
		t.Fatalf("NewSourceKind: %v", err)
	}
	tags, err := contract.NewTagSet()
	if err != nil {
		t.Fatalf("NewTagSet: %v", err)
	}
	parsed, err := contract.NewEndpoint(endpoint)
	if err != nil {
		t.Fatalf("NewEndpoint: %v", err)
	}
	cred, err := contract.NewCredentialRef(credential)
	if err != nil {
		t.Fatalf("NewCredentialRef: %v", err)
	}
	return contract.NewSource(srcID, knd, tags, parsed, cred)
}

// seamCredentialsOf returns credentials over an absolute env file path. The path is never read, because the builders do not
// read a key until a request needs one.
func seamCredentialsOf(t *testing.T) *envfile.Credentials {
	t.Helper()
	creds, err := envfile.NewWithFiles("/work/project/.env.local", func(string) string { return "" }, envfile.Files{
		FS:       fstest.MapFS{},
		SameFile: func(_, _ fs.FileInfo) bool { return false },
	})
	if err != nil {
		t.Fatalf("envfile.NewWithFiles: %v", err)
	}
	return creds
}

// noNetwork is the transport of a fake client. It sends nothing, so a builder that tries a request gets an error.
type noNetwork struct{}

// RoundTrip refuses every request.
func (noNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("the fake client sends no request")
}

// fakeClient returns an HTTP client whose transport is noNetwork.
func fakeClient() *http.Client { return &http.Client{Transport: noNetwork{}} }

// TestSeamOptionsAreEmptyWithoutATimeout checks that the Kiwi seam adds a gateway option only when it names a
// timeout. The Outline and Jira seams feed the engine, so they take no gateway option: the engine timeout is set
// when the engine is built.
func TestSeamOptionsAreEmptyWithoutATimeout(t *testing.T) {
	t.Parallel()
	if kiwiSeamOptions(seamConfig{}) != nil {
		t.Fatal("a seam without a timeout must add no option")
	}
	timed := seamConfig{timeout: time.Second}
	if len(kiwiSeamOptions(timed)) != 1 {
		t.Fatal("a seam with a timeout must add one option")
	}
}

// TestSeamBuildersReturnAGatewayWithTheSeamOff checks that the Kiwi builder returns the gateway of its own
// endpoint when its seam is off. The Outline and Jira gateways are engine gateways, which the gateway tests cover.
func TestSeamBuildersReturnAGatewayWithTheSeamOff(t *testing.T) {
	t.Parallel()
	creds := seamCredentialsOf(t)
	kiwiSrc := seamSourceOf(t, "kiwi", "https://kiwi.example.test", "EXAMPLE_KIWI_API_KEY")
	if gw, err := buildKiwi(kiwiSrc, creds, seamConfig{}); err != nil || gw == nil {
		t.Fatalf("buildKiwi with the seam off = %v, %v", gw, err)
	}
}

// TestSeamBuildersReturnAGatewayWithTheSeamOn checks that the Kiwi builder uses a seam base and client when
// its seam is on, with and without a seam timeout. The base is a loopback HTTPS address, and the fake client sends
// no request. The Outline and Jira gateways are engine gateways, which the gateway tests cover.
func TestSeamBuildersReturnAGatewayWithTheSeamOn(t *testing.T) {
	t.Parallel()
	creds := seamCredentialsOf(t)
	kiwiSrc := seamSourceOf(t, "kiwi", "https://kiwi.example.test", "EXAMPLE_KIWI_API_KEY")
	for _, timeout := range []time.Duration{0, time.Second} {
		seam := seamConfig{on: true, base: "https://127.0.0.1:9443", client: fakeClient(), timeout: timeout}
		if gw, err := buildKiwi(kiwiSrc, creds, seam); err != nil || gw == nil {
			t.Fatalf("buildKiwi with a seam (timeout %v) = %v, %v", timeout, gw, err)
		}
	}
}

// TestSeamBuildersRefuseAPlainHTTPBase checks that the Kiwi builder refuses a seam base that is not HTTPS,
// so a seam can never send a key to a plain connection, even when the setup check is skipped. The Outline and Jira
// engine builders refuse one the same way, which the gateway tests cover.
func TestSeamBuildersRefuseAPlainHTTPBase(t *testing.T) {
	t.Parallel()
	creds := seamCredentialsOf(t)
	kiwiSrc := seamSourceOf(t, "kiwi", "https://kiwi.example.test", "EXAMPLE_KIWI_API_KEY")
	plain := seamConfig{on: true, base: "http://127.0.0.1:1", client: fakeClient()}
	if _, err := buildKiwi(kiwiSrc, creds, plain); err == nil {
		t.Fatal("buildKiwi accepted a plain HTTP base")
	}
}

// TestWireSourcesRefusesAnInvalidSeamAndARelativePath checks that the wiring stops before any file is read, when a seam is
// invalid or when a configuration path is not absolute.
func TestWireSourcesRefusesAnInvalidSeamAndARelativePath(t *testing.T) {
	t.Parallel()
	bad := seamSet{contract.KindJira: seamConfig{on: true, base: "http://127.0.0.1:1"}}
	if _, err := wireSources(configpaths.Paths{Catalog: "/work/sources.yml", EnvFile: "/work/.env.local", Connectors: "", Profile: ""}, bad, testHost(), registeredKinds()); err == nil {
		t.Fatal("wireSources accepted an invalid seam")
	}
	if _, err := wireSources(configpaths.Paths{Catalog: "sources.yml", EnvFile: "relative.env", Connectors: "", Profile: ""}, seamSet{}, testHost(), registeredKinds()); err == nil {
		t.Fatal("wireSources accepted a relative env file path")
	}
	if _, err := wireSources(configpaths.Paths{Catalog: "sources.yml", EnvFile: "/work/.env.local", Connectors: "", Profile: ""}, seamSet{}, testHost(), registeredKinds()); err == nil {
		t.Fatal("wireSources accepted a relative catalog path")
	}
}

// TestRunStopsWhenASeamVariableIsInvalidBeforeAnyFileIsRead checks that an invalid seam variable stops the run with status 2,
// before the configuration paths are resolved.
func TestRunStopsWhenASeamVariableIsInvalidBeforeAnyFileIsRead(t *testing.T) {
	t.Parallel()
	getenv := func(key string) string {
		if key == "RETRIEVER_JIRA_TEST_TIMEOUT" {
			return "1s"
		}
		return ""
	}
	if status := run([]string{"--version"}, getenv, testHost()); status != 2 {
		t.Fatalf("run with an invalid seam = %d, want 2", status)
	}
}

// TestExportSinkIsReturnedForAFolder checks that the export sink the command gets is built for the folder it names. No file
// is written by this check.
func TestExportSinkIsReturnedForAFolder(t *testing.T) {
	t.Parallel()
	if exportSink("/work/exports") == nil {
		t.Fatal("exportSink returned no sink")
	}
}

// TestReadSeamRefusesAJiraSeamWithoutItsCAFile checks the error path of the Jira seam: a base without the CA file is
// refused, the same rule as the Outline seam.
func TestReadSeamRefusesAJiraSeamWithoutItsCAFile(t *testing.T) {
	t.Parallel()
	getenv := mapEnv(map[string]string{jiraseam.BaseURLEnv: "https://127.0.0.1:1"})
	if _, err := seamsFromEnv(getenv); err == nil {
		t.Fatal("readSeam accepted a Jira seam without its CA file")
	}
}

// TestSeamFromTheEnvironmentLeavesTheRedirectSeamNil checks that the environment does not set the download redirect seam. The
// production wiring reads the seam only from the environment, so the store it builds gets a nil redirect seam. The environment
// that enables a seam needs files, so this test checks the case with no variable set, for each kind.
func TestSeamFromTheEnvironmentLeavesTheRedirectSeamNil(t *testing.T) {
	t.Parallel()
	set, err := seamsFromEnv(func(string) string { return "" })
	if err != nil {
		t.Fatalf("seamsFromEnv: %v", err)
	}
	for _, kind := range seamTestKinds {
		if set[kind].redirect != nil {
			t.Fatalf("the %s seam set the redirect seam; want nil", kind)
		}
	}
}
