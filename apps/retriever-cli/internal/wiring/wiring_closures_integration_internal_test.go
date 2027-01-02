//go:build integration

package wiring

import (
	"bytes"
	"context"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/configpaths"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/inbound/graphql"
	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/jiraseam"
	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/outlineseam"
)

// newSeamFixture starts a loopback TLS server for the test and writes its certificate as the CA file.
func newSeamFixture(t *testing.T) seamFixture {
	t.Helper()
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(ca, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return seamFixture{base: srv.URL, ca: ca}
}

// client returns an HTTP client that trusts the fixture's certificate, as the seam does. The CA file is read from disk, so
// the method lives in this integration file.
func (f seamFixture) client(t *testing.T) *http.Client {
	t.Helper()
	pemBytes, err := os.ReadFile(f.ca)
	if err != nil {
		t.Fatal(err)
	}
	client, err := outlineseam.ClientFromPEM(pemBytes)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// TestGraphQLServeReportsABusyPort checks, over a real socket, that a port another process holds fails the serve command.
func TestGraphQLServeReportsABusyPort(t *testing.T) {
	t.Parallel()
	held, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() }) //nolint:errcheck // the close only frees the port the test held.
	port := mustBe[*net.TCPAddr](held.Addr()).Port
	serve := graphqlServe(sources.Service{}, &bytes.Buffer{}, graphql.Listen)
	if err := serve(t.Context(), port, func(string) {}); err == nil {
		t.Fatal("serve on a busy port returned no error")
	}
}

// TestGraphQLServeBindsLoopbackAndStopsWhenCancelled checks, over a real socket, that the serve function binds a loopback
// address, reports it, and returns cleanly once its context ends.
func TestGraphQLServeBindsLoopbackAndStopsWhenCancelled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	var addr string
	serve := graphqlServe(sources.Service{}, &bytes.Buffer{}, graphql.Listen)
	err := serve(ctx, 0, func(bound string) {
		addr = bound
		cancel()
	})
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("the bound address = %q, want a loopback address", addr)
	}
}

// testCreds returns credentials that read an empty env file through a lookup that holds nothing, so no key is present.
func testCreds(t *testing.T) *envfile.Credentials {
	t.Helper()
	creds, err := oshost.OpenEnvFile(filepath.Join(t.TempDir(), ".env.local"), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return creds
}

// TestReadSeamsTurnsOnEachKindFromItsOwnVariables checks that each seam is read from its own variables, that its timeout
// is kept, and that the seams of the other kinds stay off.
func TestReadSeamsTurnsOnEachKindFromItsOwnVariables(t *testing.T) {
	t.Parallel()
	fixture := newSeamFixture(t)
	env := mapEnv(map[string]string{
		outlineseam.BaseURLEnv: fixture.base, outlineseam.CAFileEnv: fixture.ca, outlineseam.TimeoutEnv: "500ms",
	})
	seams, err := seamsFromEnv(env)
	if err != nil {
		t.Fatalf("readSeams: %v", err)
	}
	outlineSeam := seams[contract.KindOutline]
	if !outlineSeam.on || outlineSeam.base != fixture.base || outlineSeam.timeout != 500*time.Millisecond || outlineSeam.client == nil {
		t.Fatalf("outline seam = %+v, want the fixture base, a 500ms timeout, and a client", outlineSeam)
	}
	if seams[contract.KindKiwi].on || seams[contract.KindJira].on {
		t.Fatal("the kiwi and jira seams must stay off when only the outline variables are set")
	}
	if err := checkSeams(seams); err != nil {
		t.Fatalf("checkSeams: %v", err)
	}
}

// TestReadSeamsStopsOnABadSeam checks that one invalid seam of any kind fails the read, so no command starts with a
// seam that could fall back to a real host.
func TestReadSeamsStopsOnABadSeam(t *testing.T) {
	t.Parallel()
	f := newSeamFixture(t)
	cases := map[string]map[string]string{
		"outline base without a CA file": {outlineseam.BaseURLEnv: f.base},
		"kiwi timeout without a base":    {kiwi.TimeoutEnv: "1s"},
		"jira base without a CA file":    {jiraseam.BaseURLEnv: f.base},
		"jira http base":                 {jiraseam.BaseURLEnv: "http://127.0.0.1:1", jiraseam.CAFileEnv: f.ca},
	}
	for name, vars := range cases {
		if _, err := seamsFromEnv(mapEnv(vars)); err == nil {
			t.Fatalf("%s: readSeams returned no error", name)
		}
	}
}

// TestCheckSeamsAcceptsAnOnSeamWithAGoodBase checks that a seam that is on with an HTTPS loopback base passes setup.
func TestCheckSeamsAcceptsAnOnSeamWithAGoodBase(t *testing.T) {
	t.Parallel()
	f := newSeamFixture(t)
	seams := seamSet{}
	for _, kind := range seamTestKinds {
		seams[kind] = seamConfig{on: true, base: f.base}
	}
	if err := checkSeams(seams); err != nil {
		t.Fatalf("checkSeams: %v", err)
	}
}

// TestWireSourcesStopsOnABadSeam checks that a bad seam stops the wiring before any catalog is read.
func TestWireSourcesStopsOnABadSeam(t *testing.T) {
	t.Parallel()
	paths := configpaths.Paths{Catalog: absPath(t), EnvFile: filepath.Join(t.TempDir(), ".env.local"), Connectors: "", Profile: ""}
	seams := seamSet{contract.KindJira: seamConfig{on: true, base: "http://127.0.0.1:1"}}
	if _, err := wireSources(paths, seams, realHost, registeredKinds()); err == nil {
		t.Fatal("wireSources accepted a bad seam")
	}
}

// TestWireSourcesRefusesARelativePath checks that the loaders refuse a path that is not absolute.
func TestWireSourcesRefusesARelativePath(t *testing.T) {
	t.Parallel()
	absolute := absPath(t)
	envPath := filepath.Join(t.TempDir(), ".env.local")
	if _, err := wireSources(configpaths.Paths{Catalog: absolute, EnvFile: "relative.env", Connectors: "", Profile: ""}, seamSet{}, realHost, registeredKinds()); err == nil {
		t.Fatal("wireSources accepted a relative env file path")
	}
	if _, err := wireSources(configpaths.Paths{Catalog: "sources.yml", EnvFile: envPath, Connectors: "", Profile: ""}, seamSet{}, realHost, registeredKinds()); err == nil {
		t.Fatal("wireSources accepted a relative catalog path")
	}
}

// TestWireSourcesReportsAMissingCatalog checks that a catalog file that does not exist fails the wiring.
func TestWireSourcesReportsAMissingCatalog(t *testing.T) {
	t.Parallel()
	paths := configpaths.Paths{
		Catalog:    filepath.Join(t.TempDir(), "sources.yml"),
		EnvFile:    filepath.Join(t.TempDir(), ".env.local"),
		Connectors: "",
		Profile:    "",
	}
	if _, err := wireSources(paths, seamSet{}, realHost, registeredKinds()); err == nil {
		t.Fatal("wireSources accepted a missing catalog")
	}
}

// TestWireSourcesBuildsAGatewayForEverySourceOfTheExampleCatalog checks that every source kind of the example catalog
// resolves to a gateway through the registry, with every seam off.
func TestWireSourcesBuildsAGatewayForEverySourceOfTheExampleCatalog(t *testing.T) {
	t.Parallel()
	paths := configpaths.Paths{Catalog: absPath(t), EnvFile: filepath.Join(t.TempDir(), ".env.local"), Connectors: "", Profile: ""}
	wired, err := wireSources(paths, seamSet{}, realHost, registeredKinds())
	if err != nil {
		t.Fatalf("wireSources: %v", err)
	}
	if wired.serve == nil || wired.mcp == nil {
		t.Fatal("the serve and MCP functions must be wired")
	}
	for _, src := range wired.service.Catalog.All() {
		if _, err := wired.service.Gateways.For(src); err != nil {
			t.Fatalf("gateway for %s: %v", src.ID(), err)
		}
	}
}

// TestWireSourcesBuildsSeamGatewaysForEveryKind checks that the gateways of every kind build when their seams are on.
func TestWireSourcesBuildsSeamGatewaysForEveryKind(t *testing.T) {
	t.Parallel()
	f := newSeamFixture(t)
	paths := configpaths.Paths{Catalog: absPath(t), EnvFile: filepath.Join(t.TempDir(), ".env.local"), Connectors: "", Profile: ""}
	seams := seamSet{}
	for _, kind := range seamTestKinds {
		seams[kind] = seamConfig{on: true, base: f.base, client: f.client(t), timeout: time.Second}
	}
	w, err := wireSources(paths, seams, realHost, registeredKinds())
	if err != nil {
		t.Fatalf("wireSources: %v", err)
	}
	for _, src := range w.service.Catalog.All() {
		if _, err := w.service.Gateways.For(src); err != nil {
			t.Fatalf("seam gateway for %s: %v", src.ID(), err)
		}
	}
}

// TestBuildGatewaysWithoutASeamUseTheSourceEndpoint checks that the Kiwi gateway built with the seam off is
// returned for the Kiwi kind. The Outline and Jira gateways are engine gateways, which the gateway tests cover.
func TestBuildGatewaysWithoutASeamUseTheSourceEndpoint(t *testing.T) {
	t.Parallel()
	creds := testCreds(t)
	byKind := map[contract.SourceKind]contract.Source{}
	for _, src := range exampleSources(t) {
		byKind[src.Kind()] = src
	}
	if gw, err := buildKiwi(byKind[contract.KindKiwi], creds, seamConfig{}); err != nil || gw == nil {
		t.Fatalf("buildKiwi without a seam = %v, %v", gw, err)
	}
}

// TestBuildGatewaysWithASeamUseTheSeamBase checks that the Kiwi gateway built with the seam on is returned,
// with and without a seam timeout. The Outline and Jira gateways are engine gateways, which the gateway tests
// cover.
func TestBuildGatewaysWithASeamUseTheSeamBase(t *testing.T) {
	t.Parallel()
	fixture := newSeamFixture(t)
	creds := testCreds(t)
	byKind := map[contract.SourceKind]contract.Source{}
	for _, src := range exampleSources(t) {
		byKind[src.Kind()] = src
	}
	for _, timeout := range []time.Duration{0, time.Second} {
		seam := seamConfig{on: true, base: fixture.base, client: fixture.client(t), timeout: timeout}
		if gw, err := buildKiwi(byKind[contract.KindKiwi], creds, seam); err != nil || gw == nil {
			t.Fatalf("buildKiwi with a seam (timeout %v) = %v, %v", timeout, gw, err)
		}
	}
}

// TestBuildGatewaysRefuseAnOnSeamWithANonHTTPSBase checks that the Kiwi builder refuses a seam base that is
// not HTTPS, even when it is called without the setup check. The Outline and Jira engine builders refuse one the
// same way, which the gateway tests cover.
func TestBuildGatewaysRefuseAnOnSeamWithANonHTTPSBase(t *testing.T) {
	t.Parallel()
	creds := testCreds(t)
	byKind := map[contract.SourceKind]contract.Source{}
	for _, src := range exampleSources(t) {
		byKind[src.Kind()] = src
	}
	bad := seamConfig{on: true, base: "http://127.0.0.1:1"}
	if _, err := buildKiwi(byKind[contract.KindKiwi], creds, bad); err == nil {
		t.Fatal("buildKiwi accepted an http base")
	}
}

// TestRunReturnsTheStatusOfTheCommandLine checks the composition root end to end for a command that needs no source:
// --version writes its line and returns 0, with the configuration paths pinned so the test reads no user file.
func TestRunReturnsTheStatusOfTheCommandLine(t *testing.T) {
	t.Parallel()
	getenv := envOf(map[string]string{
		"RETRIEVER_CATALOG":  absPath(t),
		"RETRIEVER_ENV_FILE": filepath.Join(t.TempDir(), ".env.local"),
	})
	if status := run([]string{"--version"}, getenv, realHost); status != 0 {
		t.Fatalf("run(--version) = %d, want 0", status)
	}
}

// TestRunStopsWhenASeamVariableIsInvalid checks that an invalid test seam stops the process with status 2 before any
// command runs.
func TestRunStopsWhenASeamVariableIsInvalid(t *testing.T) {
	t.Parallel()
	getenv := envOf(map[string]string{"RETRIEVER_JIRA_TEST_TIMEOUT": "1s"})
	if status := run([]string{"--version"}, getenv, realHost); status != 2 {
		t.Fatalf("run with an invalid seam = %d, want 2", status)
	}
}

// exampleCatalog is the example catalog the repository ships. Its path is absolute, so a test reads the same file the
// composition root reads with --catalog. Reading it is a real-disk read, so these helpers live in this integration file.
const exampleCatalog = "../../examples/sources.example.yml"

// absPath returns the absolute path of the example catalog, so a test can pass it to the path rules.
func absPath(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(exampleCatalog)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// exampleSources loads the example catalog and returns its sources.
func exampleSources(t *testing.T) []contract.Source {
	t.Helper()
	loader, err := oshost.OpenCatalog(absPath(t), registeredKinds())
	if err != nil {
		t.Fatal(err)
	}
	cat, err := loader.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cat.All()
}
