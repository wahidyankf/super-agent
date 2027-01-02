package wiring

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/inbound/cli"
	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
)

// readOnlyEnv returns an environment lookup that sets RETRIEVER_READ_ONLY to value and every other name to unset.
func readOnlyEnv(value string) func(string) string {
	return func(name string) string {
		if name == readOnlyEnvVar {
			return value
		}
		return ""
	}
}

// TestReadOnlyIsOnUnlessTheValueIsEmptyZeroOrFalse checks the rule of the switch: a value that is empty, 0, or false in
// any letter case leaves writes on, and every other value turns them off.
func TestReadOnlyIsOnUnlessTheValueIsEmptyZeroOrFalse(t *testing.T) {
	t.Parallel()

	turnedOff := []string{"", "0", "false", "FALSE", "False"}
	turnedOn := []string{"1", "2", "true", "TRUE", "yes", "no"}
	for _, value := range turnedOff {
		if oshost.EnvironmentOf(readOnlyEnv(value)).ReadOnly {
			t.Errorf("RETRIEVER_READ_ONLY=%q turned read-only mode on, want off", value)
		}
	}
	for _, value := range turnedOn {
		if !oshost.EnvironmentOf(readOnlyEnv(value)).ReadOnly {
			t.Errorf("RETRIEVER_READ_ONLY=%q left read-only mode off, want on", value)
		}
	}
}

// TestReadOnlyReachesTheServiceFromTheProcessEnvironment checks that the process environment sets the switch on the
// source service the CLI and MCP use.
func TestReadOnlyReachesTheServiceFromTheProcessEnvironment(t *testing.T) {
	t.Parallel()

	globals := cli.Globals{Catalog: examplePaths.Catalog, EnvFile: examplePaths.EnvFile, ConnectorsDir: "", Profile: ""}
	for value, want := range map[string]bool{"1": true, "0": false, "": false} {
		var deps cli.Deps
		if err := attachSourcesFrom(&deps, globals, seamSet{}, testEnv(readOnlyEnv(value)), memoryHost()); err != nil {
			t.Fatalf("attachSourcesFrom(%q) error = %v, want nil", value, err)
		}
		if got := deps.Service.ReadOnly; got != want {
			t.Errorf("RETRIEVER_READ_ONLY=%q: service ReadOnly = %v, want %v", value, got, want)
		}
	}
}

// envFileHost returns a host whose env file holds the lines in data, and reads no other file.
func envFileHost(data string) host {
	files := fstest.MapFS{
		".env.local": &fstest.MapFile{Data: []byte(data)},
	}
	memHost := memoryHost()
	memHost.openEnvFile = func(path string, _ func(string) string) (*envfile.Credentials, error) {
		return envfile.NewWithFiles(path, emptyEnv, envfile.Files{FS: files, SameFile: sameName})
	}
	return memHost
}

// TestAnEnvFileLineCannotTurnOnReadOnlyMode checks that the env file cannot set the switch: a line named
// RETRIEVER_READ_ONLY in the file leaves the service writable, because the file answers only credential names.
func TestAnEnvFileLineCannotTurnOnReadOnlyMode(t *testing.T) {
	t.Parallel()

	memHost := envFileHost("EXAMPLE_OUTLINE_API_KEY=synthetic-outline-key\nRETRIEVER_READ_ONLY=1\n")
	var deps cli.Deps
	globals := cli.Globals{Catalog: examplePaths.Catalog, EnvFile: examplePaths.EnvFile, ConnectorsDir: "", Profile: ""}
	if err := attachSourcesFrom(&deps, globals, seamSet{}, testEnv(emptyEnv), memHost); err != nil {
		t.Fatalf("attachSourcesFrom error = %v, want nil", err)
	}
	if deps.Service.ReadOnly {
		t.Fatal("an env file line turned read-only mode on, want the process environment alone to decide")
	}
}

// TestAnEnvFileLineCannotTurnOffReadOnlyMode checks the other direction: with the process environment setting the switch
// on, a line of RETRIEVER_READ_ONLY=false in the env file leaves the service read-only.
func TestAnEnvFileLineCannotTurnOffReadOnlyMode(t *testing.T) {
	t.Parallel()

	memHost := envFileHost("EXAMPLE_OUTLINE_API_KEY=synthetic-outline-key\nRETRIEVER_READ_ONLY=false\n")
	var deps cli.Deps
	globals := cli.Globals{Catalog: examplePaths.Catalog, EnvFile: examplePaths.EnvFile, ConnectorsDir: "", Profile: ""}
	if err := attachSourcesFrom(&deps, globals, seamSet{}, testEnv(readOnlyEnv("1")), memHost); err != nil {
		t.Fatalf("attachSourcesFrom error = %v, want nil", err)
	}
	if !deps.Service.ReadOnly {
		t.Fatal("an env file line of RETRIEVER_READ_ONLY=false turned read-only mode off, want the process environment to decide")
	}
}

// TestRunRefusesAWriteInReadOnlyModeWithItsCode checks the whole run: a write with the switch on exits 2, prints its
// code on standard error, and never reaches a source, because the source is not even asked.
func TestRunRefusesAWriteInReadOnlyModeWithItsCode(t *testing.T) {
	t.Parallel()

	memHost := memoryHost()
	argv := []string{
		"--catalog", examplePaths.Catalog, "--env-file", examplePaths.EnvFile,
		"--output", "json", "outline", "documents", "update", "d0c1d0c1-0000-4000-8000-000000000001", "--title", "Renamed", "--source", "docs",
	}
	if status := run(argv, readOnlyEnv("1"), memHost); status != 2 {
		t.Fatalf("run(write) with read-only on = %d, want 2", status)
	}
	stderr, ok := memHost.stderr.(*bytes.Buffer)
	if !ok || !strings.Contains(stderr.String(), "retriever.outline.read_only") {
		t.Fatalf("standard error = %q, want the code retriever.outline.read_only", stderr)
	}
}
