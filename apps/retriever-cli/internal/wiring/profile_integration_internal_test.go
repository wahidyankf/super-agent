//go:build integration

package wiring

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/catalog"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"

	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
)

// profileTree writes a profiles folder under home with a work and a personal profile, each holding a catalog with one
// Outline source whose credential carries the profile prefix.
func profileTree(t *testing.T, home string) {
	t.Helper()
	write := func(profile, id, credential string) {
		dir := filepath.Join(home, ".config", "retriever", "profiles", profile)
		if err := os.MkdirAll(filepath.Join(dir, "connectors"), 0o750); err != nil {
			t.Fatal(err)
		}
		catalogYAML := "version: 1\nsources:\n  - id: " + id + "\n    kind: outline\n" +
			"    endpoint: https://docs.example.test\n    credential_env: " + credential + "\n"
		if err := os.WriteFile(filepath.Join(dir, "sources.yml"), []byte(catalogYAML), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".env.local"), []byte(credential+"=synthetic-key\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("work", "work-docs", "WORK_OUTLINE_API_KEY")
	write("personal", "personal-docs", "PERSONAL_OUTLINE_API_KEY")
}

// profileEnv sets HOME in the process and returns the lookup of a run whose only variable is HOME. The run resolves the
// profiles folder under home, and no variable of the developer's shell reaches it.
func profileEnv(t *testing.T, home string) func(string) string {
	t.Helper()
	t.Setenv("HOME", home)
	return envOf(map[string]string{"HOME": home})
}

// recordingProfileHost returns a host over the real disk that records every catalog, env file, and connectors folder
// the wiring opens, so the test proves which profile folder a run reads.
func recordingProfileHost(home string, opened *[]string) host {
	record := func(kind, path string) { *opened = append(*opened, kind+":"+path) }
	hostDeps := realHost
	hostDeps.stdin = strings.NewReader("")
	hostDeps.stdout = &bytes.Buffer{}
	hostDeps.stderr = &bytes.Buffer{}
	hostDeps.getwd = func() (string, error) { return home, nil }
	hostDeps.openCatalog = func(path string, kinds contract.KindSet) (*catalog.Loader, error) {
		record("catalog", path)
		return oshost.OpenCatalog(path, kinds)
	}
	hostDeps.openEnvFile = func(path string, getenv func(string) string) (*envfile.Credentials, error) {
		record("env", path)
		return oshost.OpenEnvFile(path, getenv)
	}
	hostDeps.openConnectors = func(dir string) fs.FS {
		record("connectors", dir)
		return oshost.OpenConnectorsFolder(dir)
	}
	return hostDeps
}

// profileOut runs argv over a recording host, with the lookup of the run, and returns the status and the two streams.
func profileOut(t *testing.T, getenv func(string) string, argv []string, h host) (int, string, string) {
	t.Helper()
	status := run(argv, getenv, h)
	return status, mustBe[*bytes.Buffer](h.stdout).String(), mustBe[*bytes.Buffer](h.stderr).String()
}

// TestPersonalRunReadsNoWorkFolder checks F1 end to end: with work and personal profiles present, a personal run lists
// its own source, names its profile, and the recording file system shows no read of the work folder.
//
//nolint:paralleltest // it sets the process environment, which a parallel test may not.
func TestPersonalRunReadsNoWorkFolder(t *testing.T) {
	home := t.TempDir()
	profileTree(t, home)
	getenv := profileEnv(t, home)
	var opened []string
	h := recordingProfileHost(home, &opened)

	status, out, errOut := profileOut(t, getenv, []string{"--profile", "personal", "sources", "list"}, h)
	if status != 0 {
		t.Fatalf("run(sources list) = %d, want 0: %s", status, errOut)
	}
	if !strings.Contains(out, "personal-docs") || !strings.Contains(out, "(profile: personal)") {
		t.Fatalf("sources list = %q, want the personal source and profile", out)
	}
	if strings.Contains(out, "work-docs") {
		t.Fatalf("sources list = %q, must not name the work source", out)
	}
	if len(opened) == 0 {
		t.Fatal("the run opened no file, want the personal folder")
	}
	for _, entry := range opened {
		if !strings.Contains(entry, "/profiles/personal/") {
			t.Fatalf("the personal run opened %q, want only the personal folder: %q", entry, opened)
		}
		if strings.Contains(entry, "/profiles/work") {
			t.Fatalf("the personal run read the work folder: %q", entry)
		}
	}
}

// TestPersonalCatalogWithAWorkVariableFails checks F1 at load end to end: a personal catalog that names a
// work-prefixed variable fails with the prefix rule, exits 2, and keeps standard output empty.
//
//nolint:paralleltest // it sets the process environment, which a parallel test may not.
func TestPersonalCatalogWithAWorkVariableFails(t *testing.T) {
	home := t.TempDir()
	profileTree(t, home)
	getenv := profileEnv(t, home)
	personal := filepath.Join(home, ".config", "retriever", "profiles", "personal", "sources.yml")
	crossed, err := os.ReadFile(personal)
	if err != nil {
		t.Fatal(err)
	}
	crossed = []byte(strings.Replace(string(crossed), "PERSONAL_OUTLINE_API_KEY", "WORK_OUTLINE_API_KEY", 1))
	if err := os.WriteFile(personal, crossed, 0o600); err != nil {
		t.Fatal(err)
	}
	var opened []string
	h := recordingProfileHost(home, &opened)

	status, out, errOut := profileOut(t, getenv, []string{"--output", "json", "--profile", "personal", "sources", "list"}, h)
	if status != 2 || out != "" {
		t.Fatalf("run(sources list) = %d with stdout %q, want 2 with empty stdout", status, out)
	}
	if !strings.Contains(errOut, "must start with the profile prefix") {
		t.Fatalf("stderr = %q, want the prefix rule", errOut)
	}
}
