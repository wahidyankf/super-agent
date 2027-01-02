package wiring

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine/replay"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/specfolder"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/connectorspec"
)

// minimalSpec is a valid spec of one read operation, with one example. It is the smallest spec that the run can list and
// read end to end over the replay stub.
const minimalSpec = `version: 1
kind: example-wiki
summary: Reads documents of an example wiki.
endpoint:
  base_path: /v1
  host_suffix:
    - .example.test
auth:
  type: bearer
  credential_env: EXAMPLE_WIKI_API_KEY
operations:
  - id: example-wiki.docs.list
    summary: List documents.
    access: read
    method: GET
    path: /docs
    params:
      - name: limit
        type: Limit
        in: query
        required: false
        default: 20
    response:
      items: /items
      fields:
        id:
          pointer: /id
        title:
          pointer: /title
    examples:
      - request:
          limit: 20
        response:
          status: 200
          body:
            items:
              - id: doc-1
                title: First document
        expect:
          id: doc-1
          title: First document
`

// minimalCatalog is a catalog of one source of the minimal spec's kind, whose key comes from the env file.
const minimalCatalog = `version: 1
sources:
  - id: wiki
    kind: example-wiki
    endpoint: https://wiki.example.test
    credential_env: EXAMPLE_WIKI_API_KEY
`

// TestLoadSpecGivesTheCLIRowsOfOneSpecFile checks the spec loader that the composition root passes to the CLI: a valid
// file registers its kind's rows in the catalog and its command rows, and a refused file keeps its *connectorspec.Error,
// so the CLI prints its text and its code.
func TestLoadSpecGivesTheCLIRowsOfOneSpecFile(t *testing.T) {
	t.Parallel()
	specs, err := loadSpec(specfolder.File{Name: "example-wiki.yml", Data: []byte(minimalSpec)})
	if err != nil {
		t.Fatalf("loadSpec(valid) error = %v, want nil", err)
	}
	if len(specs.Rows) != 1 || specs.Rows[0].ID != "example-wiki.docs.list" {
		t.Fatalf("loadSpec(valid) rows = %+v, want the one list row", specs.Rows)
	}
	if _, ok := specs.Catalog.Lookup(specs.Rows[0].ID); !ok {
		t.Fatal("loadSpec(valid) catalog does not hold the spec row")
	}
	_, err = loadSpec(specfolder.File{Name: "bad.yml", Data: []byte("version: 1\nkind: Not A Kind\n")})
	var specErr *connectorspec.Error
	if !errors.As(err, &specErr) || specErr.File != "bad.yml" {
		t.Fatalf("loadSpec(invalid) error = %v, want the *connectorspec.Error of bad.yml", err)
	}
}

// missingFS is a folder that does not exist: listing it fails with fs.ErrNotExist.
type missingFS struct{}

// Open fails with fs.ErrNotExist for every name.
func (missingFS) Open(string) (fs.File, error) {
	return nil, fs.ErrNotExist
}

// brokenFS is a folder that exists and cannot be read: listing it fails with a fault that is not a missing name.
type brokenFS struct{}

// Open fails with a fault for every name.
func (brokenFS) Open(string) (fs.File, error) {
	return nil, errors.New("the test folder cannot be read")
}

// TestAMissingDefaultFolderLoadsNoSpec checks the default: a connectors folder that the user did not name and that does
// not exist is not an error, and it loads the bundled specs only, which offer no command of their own.
func TestAMissingDefaultFolderLoadsNoSpec(t *testing.T) {
	t.Parallel()
	h := hostOver(func() (string, error) { return "/work/project", nil }, fstest.MapFS{}, missingFS{})
	set, err := loadConnectors(h, "/var/example/.config/retriever/connectors", false)
	if err != nil {
		t.Fatalf("loadConnectors: %v", err)
	}
	if len(set.Specs) != 2 || set.Specs[0].File != "jira.yml" || set.Specs[1].File != "outline.yml" {
		t.Fatalf("set = %+v, want the bundled jira.yml and outline.yml", set.Specs)
	}
	if len(set.CLIRows) != 0 {
		t.Fatalf("set = %d CLI rows, want none", len(set.CLIRows))
	}
}

// TestAMissingNamedFolderIsRefusedWithItsCodeAndNoPath checks an explicit --connectors-dir that does not exist: it is a
// failure with one stable code, and its text names no path.
func TestAMissingNamedFolderIsRefusedWithItsCodeAndNoPath(t *testing.T) {
	t.Parallel()
	h := hostOver(func() (string, error) { return "/work/project", nil }, fstest.MapFS{}, missingFS{})
	_, err := loadConnectors(h, "/work/elsewhere/connectors", true)
	if _, ok := errors.AsType[folderError](err); !ok {
		t.Fatalf("err = %v, want a folderError", err)
	}
	var code interface{ ErrorCode() string }
	if !errors.As(err, &code) || code.ErrorCode() != "retriever.connector.folder_unavailable" {
		t.Fatalf("code = %v, want retriever.connector.folder_unavailable", err)
	}
	if strings.Contains(err.Error(), "/work") {
		t.Fatalf("error text %q names a path", err.Error())
	}
}

// TestAnUnreadableFolderIsRefused checks a folder that exists and cannot be read, for the default and the named folder
// alike: it is a folder failure, and it is never taken for an empty folder.
func TestAnUnreadableFolderIsRefused(t *testing.T) {
	t.Parallel()
	h := hostOver(func() (string, error) { return "/work/project", nil }, fstest.MapFS{}, brokenFS{})
	for _, named := range []bool{false, true} {
		_, err := loadConnectors(h, "/work/connectors", named)
		var coded folderError
		if !errors.As(err, &coded) || coded.rule != "cannot be read" {
			t.Fatalf("named=%v: err = %v, want a folderError that cannot be read", named, err)
		}
	}
}

// TestAFileThatIsNotARegularFileIsASpecFailureOfThatFile checks a spec name that is a link: the folder is read, and the
// failure names the file and the rule, and the code is the spec code.
func TestAFileThatIsNotARegularFileIsASpecFailureOfThatFile(t *testing.T) {
	t.Parallel()
	folder := fstest.MapFS{"linked.yml": &fstest.MapFile{Mode: fs.ModeSymlink}}
	h := hostOver(func() (string, error) { return "/work/project", nil }, fstest.MapFS{}, folder)
	_, err := loadConnectors(h, "/work/connectors", true)
	var specErr *connectorspec.Error
	if !errors.As(err, &specErr) {
		t.Fatalf("err = %v, want a connectorspec.Error", err)
	}
	if specErr.File != "linked.yml" || specErr.ErrorCode() != "retriever.connector.spec_invalid" {
		t.Fatalf("file = %q, code = %q; want linked.yml and retriever.connector.spec_invalid", specErr.File, specErr.ErrorCode())
	}
}

// TestAValidSpecLoadsItsKindAndItsCLIRow checks a folder with one valid spec: the run registers its kind, its digest,
// and its command row, next to the bundled jira.yml and outline.yml.
//
//nolint:cyclop // one flow checked step by step; each branch is one assertion on the result.
func TestAValidSpecLoadsItsKindAndItsCLIRow(t *testing.T) {
	t.Parallel()
	folder := fstest.MapFS{"example-wiki.yml": &fstest.MapFile{Data: []byte(minimalSpec)}}
	h := hostOver(func() (string, error) { return "/work/project", nil }, fstest.MapFS{}, folder)
	set, err := loadConnectors(h, "/work/connectors", true)
	if err != nil {
		t.Fatalf("loadConnectors: %v", err)
	}
	if len(set.Specs) != 3 || set.Specs[0].Kind.String() != "example-wiki" ||
		set.Specs[1].File != "jira.yml" || set.Specs[2].File != "outline.yml" {
		t.Fatalf("specs = %+v, want example-wiki and the bundled specs", set.Specs)
	}
	if _, ok := set.Digests["example-wiki"]; !ok {
		t.Fatalf("digests = %v, want the example-wiki digest", set.Digests)
	}
	if _, ok := set.Digests["outline"]; !ok {
		t.Fatalf("digests = %v, want the outline digest", set.Digests)
	}
	if _, ok := set.Digests["jira"]; !ok {
		t.Fatalf("digests = %v, want the jira digest", set.Digests)
	}
	if len(set.CLIRows) != 1 || set.CLIRows[0].CLI != "example-wiki docs list" {
		t.Fatalf("CLI rows = %+v, want example-wiki docs list", set.CLIRows)
	}
}

// TestAnInvalidSpecStopsLoadingNamingItsFile checks a spec with a fault: the load stops, and the failure names the file and
// never a value of the spec.
func TestAnInvalidSpecStopsLoadingNamingItsFile(t *testing.T) {
	t.Parallel()
	bad := strings.Replace(minimalSpec, "kind: example-wiki", "kind: outline", 1)
	folder := fstest.MapFS{"bad.yml": &fstest.MapFile{Data: []byte(bad)}}
	h := hostOver(func() (string, error) { return "/work/project", nil }, fstest.MapFS{}, folder)
	_, err := loadConnectors(h, "/work/connectors", true)
	if err == nil || !strings.Contains(err.Error(), "bad.yml") {
		t.Fatalf("err = %v, want a failure that names bad.yml", err)
	}
	if strings.Contains(err.Error(), "Reads documents") {
		t.Fatalf("error text %q carries a value of the spec", err.Error())
	}
}

// TestASpecCommandRunsOverTheReplayStub checks the whole run of a spec command: the catalog names the spec's kind, the
// spec's engine reads through the replay stub, and the command prints the mapped document with exit 0.
func TestASpecCommandRunsOverTheReplayStub(t *testing.T) {
	t.Parallel()
	model := mustSpec(t, minimalSpec)
	stub, err := replay.New(model)
	if err != nil {
		t.Fatalf("replay.New: %v", err)
	}
	root := fstest.MapFS{
		"sources.yml": &fstest.MapFile{Data: []byte(minimalCatalog)},
		"keys.env":    &fstest.MapFile{Data: []byte("EXAMPLE_WIKI_API_KEY=example-key\n")},
	}
	folder := fstest.MapFS{"example-wiki.yml": &fstest.MapFile{Data: []byte(minimalSpec)}}
	hostDeps := hostOver(func() (string, error) { return "/work/project", nil }, root, folder)
	hostDeps.engine = testEngineSeam()
	hostDeps.engine.transport = stub

	status := run([]string{
		"--catalog", "/work/project/sources.yml", "--env-file", "/work/project/keys.env",
		"--connectors-dir", "/work/connectors", "example-wiki", "docs", "list",
	}, func(string) string { return "" }, hostDeps)
	out := mustBe[*bytes.Buffer](hostDeps.stdout).String()
	if status != 0 || !strings.Contains(out, "doc-1") {
		t.Fatalf("status = %d, stdout = %q; want 0 and doc-1", status, out)
	}
}

// TestAnExplicitMissingConnectorsFolderExitsTwoWithItsCode checks a run that names a folder which does not exist: the
// sources command exits 2, and the JSON body carries the folder code.
func TestAnExplicitMissingConnectorsFolderExitsTwoWithItsCode(t *testing.T) {
	t.Parallel()
	root := fstest.MapFS{"sources.yml": &fstest.MapFile{Data: []byte(minimalCatalog)}}
	h := hostOver(func() (string, error) { return "/work/project", nil }, root, missingFS{})
	status := run([]string{
		"--output", "json", "--catalog", "/work/project/sources.yml", "--env-file", "/work/project/keys.env",
		"--connectors-dir", "/work/nope", "sources", "list",
	}, func(string) string { return "" }, h)
	out := mustBe[*bytes.Buffer](h.stdout).String() + mustBe[*bytes.Buffer](h.stderr).String()
	if status != 2 || !strings.Contains(out, "retriever.connector.folder_unavailable") {
		t.Fatalf("status = %d, output = %q; want 2 and the folder code", status, out)
	}
}

// TestASpecEngineWithoutItsPortsIsRefused checks the builder: an engine that the host gives no clock is refused by the
// engine's own rule, and the refusal reaches the caller.
func TestASpecEngineWithoutItsPortsIsRefused(t *testing.T) {
	t.Parallel()
	folder := fstest.MapFS{"example-wiki.yml": &fstest.MapFile{Data: []byte(minimalSpec)}}
	h := hostOver(func() (string, error) { return "/work/project", nil }, fstest.MapFS{}, folder)
	set, err := loadConnectors(h, "/work/connectors", true)
	if err != nil {
		t.Fatalf("loadConnectors: %v", err)
	}
	kind, err := set.Kinds.Kind("example-wiki")
	if err != nil {
		t.Fatalf("Kind: %v", err)
	}
	src := testSource(t, kind)
	if _, err := buildSpec(set.Specs[0].Model, src, engineSeam{}, nil); !errors.Is(err, engine.ErrNotConfigured) {
		t.Fatalf("buildSpec without a clock = %v, want engine.ErrNotConfigured", err)
	}
}

// testSource returns a source of kind whose endpoint is the example host and whose key variable is the example's.
func testSource(t *testing.T, kind contract.SourceKind) contract.Source {
	t.Helper()
	srcID, err := contract.NewSourceID("wiki")
	if err != nil {
		t.Fatalf("NewSourceID: %v", err)
	}
	endpoint, err := contract.NewEndpoint("https://wiki.example.test")
	if err != nil {
		t.Fatalf("NewEndpoint: %v", err)
	}
	ref, err := contract.NewCredentialRef("EXAMPLE_WIKI_API_KEY")
	if err != nil {
		t.Fatalf("NewCredentialRef: %v", err)
	}
	tags, err := contract.NewTagSet()
	if err != nil {
		t.Fatalf("NewTagSet: %v", err)
	}
	return contract.NewSource(srcID, kind, tags, endpoint, ref)
}

// TestTheSpecFileCapIsTheSpecModuleCap checks that the folder reader caps each file at the spec module's size, so the two
// never disagree about how large a spec may be.
func TestTheSpecFileCapIsTheSpecModuleCap(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("a", spec.MaxBytes+1)
	folder := fstest.MapFS{"big.yml": &fstest.MapFile{Data: []byte(big)}}
	_, err := specfolder.Read(folder, spec.MaxBytes)
	if _, ok := errors.AsType[specfolder.FileError](err); !ok {
		t.Fatalf("Read over the cap = %v, want a FileError", err)
	}
}

// TestWithBundledPassesALoadFailureThrough checks that a user-folder failure stops start-up before the merge,
// carrying the failure unchanged.
func TestWithBundledPassesALoadFailureThrough(t *testing.T) {
	t.Parallel()
	want := errors.New("no folder")
	_, err := withBundled(connectorspec.Set{Specs: nil, Kinds: contract.KindSet{}, Operations: operations.Catalog{}, CLIRows: nil, Digests: nil}, want)
	if !errors.Is(err, want) {
		t.Fatalf("withBundled = %v, want the load failure", err)
	}
}

// mustSpec validates src and returns its model, failing the test when the spec is refused.
func mustSpec(t *testing.T, src string) *spec.Spec {
	t.Helper()
	res := spec.Validate([]byte(src))
	if !res.Valid() {
		t.Fatalf("spec refused: %v", res.Findings)
	}
	return res.Spec
}
