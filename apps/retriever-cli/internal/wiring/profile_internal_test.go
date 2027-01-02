package wiring

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/catalog"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/inbound/cli"
)

// personalCatalogYAML is a catalog with one Outline source whose credential carries the personal prefix.
const personalCatalogYAML = `version: 1
sources:
  - id: docs
    kind: outline
    endpoint: https://docs.example.test
    credential_env: PERSONAL_OUTLINE_API_KEY
`

// profileGetenv returns a lookup that holds only HOME, under /cfg, so the profiles folder
// (/cfg/.config/retriever/profiles) is fixed without the real disk.
func profileGetenv() func(string) string {
	return func(key string) string {
		if key == "HOME" {
			return "/cfg"
		}
		return ""
	}
}

// profileTestHost returns the unit-test host whose profiles folder holds the work and personal profiles, and whose
// catalog file holds personalCatalogYAML. The catalog path the wiring opens is recorded in gotCatalog.
func profileTestHost(gotCatalog *string) host {
	files := fstest.MapFS{"sources.yml": &fstest.MapFile{Data: []byte(personalCatalogYAML)}}
	hostDeps := testHost()
	hostDeps.isDir = func(path string) bool { return path == "/cfg/.config/retriever/profiles" }
	hostDeps.isSymlink = func(string) bool { return false }
	hostDeps.openCatalog = func(path string, kinds contract.KindSet) (*catalog.Loader, error) {
		*gotCatalog = path
		return catalog.NewWithFiles(path, catalog.Files{FS: files, SameFile: sameName}, kinds)
	}
	return hostDeps
}

// profileCode returns the stable code of a setup error that carries its own code.
func profileCode(err error) string {
	type coder interface{ ErrorCode() string }
	if coded, ok := err.(coder); ok {
		return coded.ErrorCode()
	}
	return ""
}

// TestAttachSourcesSelectsTheProfileFolder checks that a personal run resolves the personal catalog, and that the
// service names the profile the sources list prints.
func TestAttachSourcesSelectsTheProfileFolder(t *testing.T) {
	t.Parallel()
	var deps cli.Deps
	var gotCatalog string
	h := profileTestHost(&gotCatalog)
	globals := cli.Globals{Profile: "personal", Catalog: "", EnvFile: "", ConnectorsDir: ""}
	if err := attachSourcesFrom(&deps, globals, seamSet{}, testEnv(profileGetenv()), h); err != nil {
		t.Fatalf("attachSourcesFrom: %v", err)
	}
	if want := "/cfg/.config/retriever/profiles/personal/sources.yml"; gotCatalog != want {
		t.Fatalf("catalog path = %q, want %q", gotCatalog, want)
	}
	if deps.Service.Profile != "personal" {
		t.Fatalf("service profile = %q, want personal", deps.Service.Profile)
	}
}

// TestAttachSourcesRefusesProfilesWithNoChoice checks F3: profiles exist, none is chosen, and the setup error carries
// the profile_required code before any catalog is opened.
func TestAttachSourcesRefusesProfilesWithNoChoice(t *testing.T) {
	t.Parallel()
	var deps cli.Deps
	var gotCatalog string
	h := profileTestHost(&gotCatalog)
	if err := attachSourcesFrom(&deps, cli.Globals{Catalog: "", EnvFile: "", ConnectorsDir: "", Profile: ""}, seamSet{}, testEnv(profileGetenv()), h); profileCode(err) !=
		"retriever.usage.profile_required" {
		t.Fatalf("attachSourcesFrom error = %v, want the profile_required code", err)
	}
	if gotCatalog != "" {
		t.Fatalf("catalog opened at %q, want no catalog read", gotCatalog)
	}
}

// TestAttachSourcesRefusesAnExplicitCatalogWithAProfile checks F2: a profile together with --catalog is a usage error.
func TestAttachSourcesRefusesAnExplicitCatalogWithAProfile(t *testing.T) {
	t.Parallel()
	var deps cli.Deps
	var gotCatalog string
	h := profileTestHost(&gotCatalog)
	globals := cli.Globals{Profile: "personal", Catalog: "/elsewhere/sources.yml", EnvFile: "", ConnectorsDir: ""}
	if err := attachSourcesFrom(&deps, globals, seamSet{}, testEnv(profileGetenv()), h); profileCode(err) !=
		"retriever.usage.profile_invalid" {
		t.Fatalf("attachSourcesFrom error = %v, want the profile_invalid code", err)
	}
}

// TestRunProfilesWithNoChoiceReportsProfileRequired checks the gate: profiles exist, no profile is chosen, and any
// source command exits 2 with retriever.usage.profile_required and empty standard output.
func TestRunProfilesWithNoChoiceReportsProfileRequired(t *testing.T) {
	t.Parallel()
	var gotCatalog string
	hostDeps := profileTestHost(&gotCatalog)
	argv := []string{"--output", "json", "sources", "list"}
	if status := run(argv, profileGetenv(), hostDeps); status != 2 {
		t.Fatalf("run(sources list) = %d, want 2", status)
	}
	if out := mustBe[*bytes.Buffer](hostDeps.stdout).String(); out != "" {
		t.Fatalf("standard output = %q, want empty", out)
	}
	if errOut := mustBe[*bytes.Buffer](hostDeps.stderr).String(); !strings.Contains(errOut, `"code":"retriever.usage.profile_required"`) {
		t.Fatalf("standard error = %q, want the profile_required code", errOut)
	}
}

// TestRunProfileTraversalExitsTwo checks the gate: --profile ../other exits 2, because the name escapes its folder.
func TestRunProfileTraversalExitsTwo(t *testing.T) {
	t.Parallel()
	var gotCatalog string
	h := profileTestHost(&gotCatalog)
	argv := []string{"--profile", "../other", "sources", "list"}
	if status := run(argv, profileGetenv(), h); status != 2 {
		t.Fatalf("run(sources list) = %d, want 2", status)
	}
	if out := mustBe[*bytes.Buffer](h.stdout).String(); out != "" {
		t.Fatalf("standard output = %q, want empty", out)
	}
}

// TestRunPersonalSourcesListNamesTheProfile checks F4 end to end: a personal run lists its sources and names the
// active profile.
func TestRunPersonalSourcesListNamesTheProfile(t *testing.T) {
	t.Parallel()
	var gotCatalog string
	h := profileTestHost(&gotCatalog)
	argv := []string{"--profile", "personal", "sources", "list"}
	if status := run(argv, profileGetenv(), h); status != 0 {
		t.Fatalf("run(sources list) = %d, want 0: %s", status, mustBe[*bytes.Buffer](h.stderr).String())
	}
	if out := mustBe[*bytes.Buffer](h.stdout).String(); !strings.Contains(out, "(profile: personal)") {
		t.Fatalf("sources list = %q, want the personal profile", out)
	}
}
