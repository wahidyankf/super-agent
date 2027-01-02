// Package wiring is the composition root of the retriever binary: it resolves the configuration paths, wires the real
// adapters to the core ports, and hands control to the CLI adapter. Only the binary's main package imports it.
package wiring

import (
	"fmt"
	"io"
	"os"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/configpaths"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/inbound/cli"
	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/inbound/mcp"
	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
)

// Main runs one command line of the real process on the real host, and returns the process exit code. It reads the
// environment once, at startup, through the configuration adapter, and passes the values inward.
func Main(argv []string) int {
	return runEnv(argv, oshost.ReadEnvironment(), realHost)
}

// run runs one command line with the environment that the lookup holds. A test runs a command line with fakes this way.
func run(argv []string, getenv func(string) string, hostDeps host) int {
	return runEnv(argv, oshost.EnvironmentOf(getenv), hostDeps)
}

// runEnv builds the dependencies, runs one command line, and returns the process exit code. The command line, the
// environment, and the host are parameters, so a test runs any command line with fakes and changes no real process state.
func runEnv(argv []string, env oshost.Environment, hostDeps host) int {
	// An invalid test seam of any kind stops every command. It must never fall back to a production host.
	seams, err := seamSetOf(env.Seams())
	if err != nil {
		return startupFailure(hostDeps.stderr, argv, err)
	}

	// A malformed command line is reported by cli.Run, which parses it again, so the path options are read best-effort here.
	globals, _ := cli.ParseGlobals(argv) //nolint:errcheck // cli.Run parses the line again and reports its error.

	deps := cli.Deps{
		Ports:    ports.Ports{},
		Stdin:    hostDeps.stdin,
		Stdout:   hostDeps.stdout,
		Stderr:   hostDeps.stderr,
		Getenv:   cli.SecretLookup(env.Lookup),
		ReadFile: os.ReadFile,
		OpenFile: openValuesFile,
		LoadSpec: loadSpec,
		// The connector test command renders the MCP text of a spec with the MCP adapter's own renderer.
		ToolsText: mcp.ToolsJSON,
		Now:       hostDeps.now,
		Sink:      hostDeps.exportSink,
		// The attachment commands read and write the local disk through the host's files.
		AttachmentFiles: hostDeps.attachments,
	}
	deps.SetupErr = attachSourcesFrom(&deps, globals, seams, env, hostDeps)
	return cli.Run(argv, deps)
}

// exportSink returns the sink that writes the exported Markdown files into the folder the --out flag names.
func exportSink(dir string) ports.ExportSink {
	return oshost.ExportFolder(dir)
}

// readOnlyEnvVar names the environment variable that turns read-only mode on. Only the process environment sets it.
const readOnlyEnvVar = "RETRIEVER_READ_ONLY"

// startupFailure reports a failure that stops the process before the CLI runs, and returns its exit status. The message
// goes to stderr only. Every failure of the tool that is not a result exits 2 (CLI convention 001).
func startupFailure(stderr io.Writer, argv []string, err error) int {
	fmt.Fprintf(stderr, "retriever: %v\n", err) //nolint:errcheck // stderr is the last channel; nothing else can carry its failure.
	return cli.StartupStatus(argv)
}

// attachSourcesFrom resolves the configuration paths and wires the sources of every kind into deps. The seams and the
// read-only switch come from the one startup read, and the environment and the host are passed in, so a test can set the path rules and the files without changing the real process. A failure is
// returned, so the CLI records it as the setup error, and only the commands that need the sources report it.
func attachSourcesFrom(deps *cli.Deps, globals cli.Globals, seams seamSet, env oshost.Environment, hostDeps host) error {
	getenv := env.Lookup
	paths, err := configpaths.Resolve(configpaths.Inputs{
		CatalogFlag:    globals.Catalog,
		EnvFileFlag:    globals.EnvFile,
		ConnectorsFlag: globals.ConnectorsDir,
		ProfileFlag:    globals.Profile,
		Getenv:         getenv,
		Getwd:          hostDeps.getwd,
		Exists:         hostDeps.exists,
		IsDir:          hostDeps.isDir,
		IsSymlink:      hostDeps.isSymlink,
	})
	if err != nil {
		return err
	}
	set, err := loadConnectors(hostDeps, paths.Connectors, globals.ConnectorsDir != "")
	if err != nil {
		return err
	}
	// The spec commands are registered before the wiring, so a catalog that fails to load still reports its failure
	// through the command that names the spec kind, and not as an unknown command.
	deps.Specs = cli.Specs{Catalog: set.Operations, Rows: set.CLIRows}
	// The credential reader reads its names through the same lookup as the paths and the switches.
	hostDeps.environment = getenv
	w, err := wireSourcesWith(paths, seams, hostDeps, set, env.ReadOnly)
	if err != nil {
		return err
	}
	deps.Service, deps.Serve, deps.MCP = w.service, w.serve, w.mcp
	return nil
}

// openValuesFile opens a values file for reading. The caller reads it up to its own size limit, so the file is never held
// whole.
func openValuesFile(name string) (io.ReadCloser, error) {
	file, err := os.Open(name) //nolint:gosec // the name is the operator's own --values path, and reading it is the purpose.
	if err != nil {
		return nil, fmt.Errorf("opening the values file: %w", err)
	}
	return file, nil
}
