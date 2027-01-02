// Package cli is the inbound adapter: it parses the command line, calls the core use cases through the ports it is given,
// and reports the result and every failure in one place.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/configpaths"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/specfolder"
)

// Version is the retriever release printed by --version.
const Version = "0.4.2"

// alphaBanner follows the version on --version. The tool is pre-release, so its interface may still change.
const alphaBanner = "ALPHA: expect breaking changes"

// The exit statuses a command may return (CLI convention 001). A command returns only the ones its help page lists.
const (
	exitOK       = 0
	exitNegative = 1
	exitFailed   = 2
	exitTimedOut = 124
	exitRefused  = 125
)

// schemaVersion is the version of the JSON documents the CLI prints, including the failure body.
const schemaVersion = 1

// ServeFunc runs the GraphQL server on the loopback address until ctx ends, then shuts down. The composition root
// binds the listener, where port 0 picks a free port. It calls ready with the bound address once the listener is up.
type ServeFunc func(ctx context.Context, port int, ready func(addr string)) error

// MCPFunc runs one MCP session, offering the tools of
// the resources that --tools names (nil when the flag is absent, which offers every resource). It reads requests from in
// and writes replies to out, until the client closes in or ctx ends. The composition root binds it to the source service
// and the logger. The CLI passes the process streams.
type MCPFunc func(ctx context.Context, resources []string, in io.Reader, out io.Writer) error

// SinkFactory returns the export sink that writes into the folder the --out flag names. The composition root chooses the
// sink, so another sink can replace the default Markdown-files sink without a change to the CLI.
type SinkFactory func(dir string) ports.ExportSink

// Deps are the outside dependencies the CLI needs. The composition root builds them.
type Deps struct {
	Ports  ports.Ports
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	// ReadFile reads the bytes of one file. The connector commands check the
	// spec file it names; every other command leaves it alone.
	ReadFile func(string) ([]byte, error)
	// OpenFile opens the values file that --values names. The run reads it up to 1 MiB and no further. Nil means no values
	// file can be read.
	OpenFile func(string) (io.ReadCloser, error)
	Now      func() time.Time
	// Context is the parent of the context that serve and mcp run under. SIGINT and SIGTERM cancel that context with
	// SignalCause, so a caller can end either command as a signal would, without sending one. Nil means Background.
	Context context.Context //nolint:containedctx // one Run is one request; Deps hands the caller's context to it.
	// Notify and Stop are the signal source of serve and mcp: Notify registers the channel for the signals, and Stop
	// releases it. Nil means os/signal, the process's own handler, which a unit test replaces.
	Notify func(c chan<- os.Signal, sig ...os.Signal)
	Stop   func(c chan<- os.Signal)
	// Service serves the sources, outline, kiwi, jira, and document commands. Serve runs the GraphQL server, MCP runs the
	// MCP server, and Sink builds the export sink. SetupErr says why the wiring is missing, when it is.
	Service sources.Service
	Serve   ServeFunc
	MCP     MCPFunc
	Sink    SinkFactory
	// AttachmentFiles is the local disk of the attachment commands. The composition root passes the real files, and a
	// unit test passes a fake. Nil means the commands are not configured.
	AttachmentFiles ports.AttachmentFiles
	SetupErr        error
	// LoadSpec checks one connector spec file and returns what it registers. The connector test command derives the
	// CLI and MCP texts of the spec from it. The composition root passes the connector spec loader. Nil means no loader,
	// and the connector test command then reports that the tool is not configured for it.
	LoadSpec SpecLoader
	// ToolsText renders the MCP tools of the rows it is given. The connector test command derives the MCP text of a spec
	// from it. The composition root passes the MCP adapter's renderer. Nil means no renderer, and the connector test
	// command then reports that the tool is not configured for it.
	ToolsText ToolsTextFunc
	// Specs are the connector specs that the run loaded. Their commands exist even when the wiring failed, so that the failure
	// is reported by the command that names the kind. The zero value registers no spec.
	Specs Specs
}

// Specs is what the connector specs of a run register with the CLI: the operation catalog that knows their kinds, and the
// CLI rows of the spec kinds, which become one command group per kind.
type Specs struct {
	Catalog operations.Catalog
	Rows    []operations.Row
}

// SpecLoader loads one connector spec file, and returns the operation catalog and the CLI rows it registers. A refused
// spec is an error that names the file, the field, and the rule, never a value.
type SpecLoader func(file specfolder.File) (Specs, error)

// ToolsTextFunc returns the canonical JSON of the MCP tools of the given rows, in order.
type ToolsTextFunc func(rows []operations.Row) []byte

// runtime is what a leaf action reads: the ports, the output writers, the parsed output format, and the wiring.
type runtime struct {
	ports    ports.Ports
	ctx      context.Context //nolint:containedctx // the context of the one leaf action this runtime serves.
	out      io.Writer
	stdin    io.Reader
	stdout   io.Writer
	stderr   io.Writer
	getenv   func(string) string
	readFile func(string) ([]byte, error)
	// tree is the command tree of the run, which the describe command prints.
	tree      *command
	loadSpec  SpecLoader
	toolsText ToolsTextFunc
	format    contract.OutputFormat
	service   sources.Service
	serve     ServeFunc
	mcp       MCPFunc
	sink      SinkFactory
	files     ports.AttachmentFiles
	notify    func(c chan<- os.Signal, sig ...os.Signal)
	stop      func(c chan<- os.Signal)
	setupErr  error
	// command is the full path of the command that runs, such as "retriever outline documents get", for the failure body.
	command string
}

// exitStatusError is an error a leaf returns to set the process status itself. A nil err means the status carries no message,
// which is how a search with no match returns 1.
type exitStatusError struct {
	code int
	err  error
}

func (e exitStatusError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit status %d", e.code)
	}
	return e.err.Error()
}

func (e exitStatusError) Unwrap() error { return e.err }

// Run executes one retriever command line and returns the process exit status. A panic inside a command is reported as
// the internal failure with status 2, and it never reaches the caller as a crash. A write to standard output or standard
// error that meets a closed reader ends the command with status 141, as the built binary ends by SIGPIPE.
func Run(argv []string, d Deps) int {
	stdout := &pipeWatch{w: orDiscard(d.Stdout), broken: false}
	stderr := &pipeWatch{w: orDiscard(d.Stderr), broken: false}
	d.Stdout, d.Stderr = stdout, stderr
	status := run(argv, d)
	if stdout.broken || stderr.broken {
		return exitBrokenPipe
	}
	return status
}

// run is Run without the closed-pipe check. It parses the command line, runs the leaf, and reports every failure. A
// panic anywhere below is reported as a failure of the command that was running.
func run(argv []string, deps Deps) int {
	deps = withDefaults(deps)
	command := toolName
	status := exitFailed
	func() {
		defer func() {
			if r := recover(); r != nil {
				reportPanic(deps.Stderr, outputFormat(argv), command)
				status = exitFailed
			}
		}()
		status = dispatch(argv, deps, &command)
	}()
	return status
}

// withDefaults fills the optional fields of deps: the real clock, a background context, and the process's own signal
// source.
func withDefaults(deps Deps) Deps {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Context == nil {
		deps.Context = context.Background()
	}
	if deps.Notify == nil {
		deps.Notify = signal.Notify
	}
	if deps.Stop == nil {
		deps.Stop = signal.Stop
	}
	return deps
}

// dispatch parses the command line, runs the leaf it names, and returns the exit status. It keeps command, the full
// path of the command that runs, up to date, so a panic is reported under that command.
func dispatch(argv []string, deps Deps, command *string) int {
	glob, rest, err := splitGlobals(argv)
	if err != nil {
		return reportUsage(deps.Stderr, glob.format(), *command, toolName, err.Error(), "")
	}
	if status, done := checkGlobals(deps, glob, *command); done {
		return status
	}
	if len(rest) > 0 && rest[0] == "help" {
		glob.help = true
		rest = rest[1:]
	}
	root := commandTreeWith(deps.Specs.Catalog, deps.Specs.Rows)
	cur, path, idx := walk(root, rest)
	*command = strings.Join(path, " ")
	area := areaOf(path)
	if glob.help {
		writeHelp(helpStream(deps, cur), path, cur)
		return exitOK
	}
	if cur.leaf == nil {
		if idx < len(rest) {
			return reportUsage(deps.Stderr, glob.format(), *command, area, "unrecognized argument: "+rest[idx], path[0]+" --help")
		}
		return reportUsage(deps.Stderr, glob.format(), *command, area, "no valid subcommand has been specified", *command+" --help")
	}
	if refusal := dryRunRefusal(glob, cur.leaf); refusal != nil {
		return reportUsage(deps.Stderr, glob.format(), *command, area, refusal.Error(), *command+" --help")
	}
	inv, err := parseLeaf(deps, glob, root, cur.leaf, rest[idx:], *command)
	if err != nil {
		return reportUsage(deps.Stderr, glob.format(), *command, area, err.Error(), *command+" --help")
	}
	return finish(deps.Stderr, inv.rt.format, *command, area, cur.leaf.run(inv))
}

// parseLeaf parses the tokens of the leaf that the run dispatched to, and prepares its invocation: the runtime, the command
// tree the describe command prints, the values file, and the standard input of its text flags.
func parseLeaf(deps Deps, glob globals, tree *command, leafCmd *leaf, tokens []string, command string) (*invocation, error) {
	inv, err := leafCmd.parseTokens(tokens)
	if err != nil {
		return nil, err
	}
	inv.dryRun = glob.dryRun
	inv.rt = runtimeFor(deps, glob.format(), command)
	inv.rt.tree = tree
	if err := prepareInvocation(inv, leafCmd, glob.values, deps.OpenFile); err != nil {
		return nil, err
	}
	return inv, nil
}

// checkGlobals refuses a --color or --output value the tool does not know, and answers --version. done is true when
// the command line ends here, with status as its exit status.
func checkGlobals(deps Deps, glob globals, command string) (int, bool) {
	if glob.color != "" && glob.color != "auto" && glob.color != "always" && glob.color != "never" {
		return reportUsage(deps.Stderr, glob.format(), command, toolName, "--color must be auto, always, or never", ""), true
	}
	if glob.output != "" && glob.output != "text" && glob.output != "json" {
		return reportUsage(deps.Stderr, contract.FormatText, command, toolName, "--output must be text or json", ""), true
	}
	if glob.version {
		printf(deps.Stdout, "retriever %s\n%s\n", Version, alphaBanner)
		return exitOK, true
	}
	return exitOK, false
}

// helpStream returns where the help of cur goes. A protocol leaf keeps standard output for its messages, so its help
// and notes go to standard error.
func helpStream(deps Deps, cur *command) io.Writer {
	if cur.leaf != nil && cur.leaf.protocol {
		return deps.Stderr
	}
	return deps.Stdout
}

// runtimeFor builds what a leaf action reads from deps, the parsed output format, and the full command path. A nil
// standard input reads as empty.
func runtimeFor(deps Deps, format contract.OutputFormat, command string) *runtime {
	stdin := deps.Stdin
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	return &runtime{
		ports:     deps.Ports,
		ctx:       deps.Context,
		out:       deps.Stdout,
		stdin:     stdin,
		stdout:    deps.Stdout,
		stderr:    deps.Stderr,
		getenv:    deps.Getenv,
		readFile:  deps.ReadFile,
		loadSpec:  deps.LoadSpec,
		toolsText: deps.ToolsText,
		format:    format,
		service:   deps.Service,
		serve:     deps.Serve,
		mcp:       deps.MCP,
		sink:      deps.Sink,
		files:     deps.AttachmentFiles,
		notify:    deps.Notify,
		stop:      deps.Stop,
		setupErr:  deps.SetupErr,
		command:   command,
	}
}

// finish returns the exit status of a leaf that returned err, and reports the failure on stderr. An exitStatusError sets
// the status itself, and reports its error only when it carries one.
func finish(stderr io.Writer, format contract.OutputFormat, command, area string, err error) int {
	if err == nil {
		return exitOK
	}
	if st, ok := errors.AsType[exitStatusError](err); ok {
		if st.err != nil {
			return report(stderr, format, command, area, st.code, st.err)
		}
		return st.code
	}
	return report(stderr, format, command, area, exitStatusOf(err), err)
}

// walk descends the command tree along rest. It returns the deepest command it reaches, that command's path, and how many
// tokens of rest it used. A node that is both a leaf and a group, such as outline collections, descends only when the next
// token names one of its children; any other token is left for the leaf.
func walk(tree *command, rest []string) (*command, []string, int) {
	cur, path, idx := tree, []string{toolName}, 0
	for idx < len(rest) {
		next := cur.child(rest[idx])
		if next == nil {
			break
		}
		cur = next
		path = append(path, next.name)
		idx++
	}
	return cur, path, idx
}

// StartupStatus returns the exit status of a failure that stops the process before Run is called, such as a failed
// startup of the wiring. Every failure of the tool that is not a result exits 2, so the status is the same for every
// command (CLI convention 001).
func StartupStatus(_ []string) int {
	return exitFailed
}

// Globals are the path options a caller may give before, after, or between subcommand names. The composition root reads
// them before it wires the sources, so the catalog and the env file are found from the same flags the CLI parses.
type Globals struct {
	// Catalog and EnvFile hold the values of --catalog and --env-file, or "" when the flag is absent.
	Catalog string
	EnvFile string
	// ConnectorsDir holds the value of --connectors-dir, or "" when the flag is absent.
	ConnectorsDir string
	// Profile holds the value of --profile, or "" when the flag is absent.
	Profile string
}

// ParseGlobals returns the path options of argv. A malformed command line returns the error that Run would report.
func ParseGlobals(argv []string) (Globals, error) {
	g, _, err := splitGlobals(argv)
	return Globals{Catalog: g.catalog, EnvFile: g.envFile, ConnectorsDir: g.connectors, Profile: g.profile}, err
}

// outputFormat returns the format named by --output in argv, text when it is absent or malformed. It chooses the stream
// form of a failure that happens before the command line parses.
func outputFormat(argv []string) contract.OutputFormat {
	// A parse error is reported when Run parses the line again; here the partial parse still names the format.
	g, _, _ := splitGlobals(argv) //nolint:errcheck // Run reports the parse error; this reads the format only.
	return g.format()
}

// areaOf returns the namespace of the codes a command reports: the word after the tool name, such as outline, sources,
// or serve. The tool's own root reports under usage.
func areaOf(path []string) string {
	const areaIndex = 1
	if len(path) > areaIndex {
		return path[areaIndex]
	}
	return "usage"
}

// exitStatusOf returns the exit status of an error that carries no status of its own. A timeout and a rate limit are
// both bounded waits that ended in a retryable failure, so both exit 124. A refused setup is the environment refusing
// before work starts. Every other failure did not complete.
func exitStatusOf(err error) int {
	var refused refusedError
	switch {
	case errors.Is(err, contract.ErrTimedOut), errors.Is(err, context.DeadlineExceeded), errors.Is(err, contract.ErrSourceRateLimited):
		return exitTimedOut
	case errors.As(err, &refused), errors.Is(err, configpaths.ErrRefused):
		return exitRefused
	}
	return exitFailed
}

// refusedError marks a failure that the environment caused before any work started, such as a loopback port that another
// process already holds. The CLI reports it with status 125.
type refusedError struct {
	err error
}

func (e refusedError) Error() string { return e.err.Error() }

func (e refusedError) Unwrap() error { return e.err }

// report prints one failure and returns its exit status. In JSON mode the failure body goes to standard error. In text
// mode the message goes to standard error as one "retriever: " line. Standard output stays empty either way.
func report(stderr io.Writer, format contract.OutputFormat, command, area string, status int, err error) int {
	message := publicMessage(err)
	if format == contract.FormatJSON {
		writeErrorBody(stderr, command, status, errorCode(err, area), message, retryable(err))
		return status
	}
	printf(stderr, "retriever: %s\n", message)
	return status
}

// reportUsage prints a usage mistake and returns status 2. A usage mistake is never a result, so standard output stays
// empty. hint, when given, names the help command to run for the correct form.
func reportUsage(stderr io.Writer, format contract.OutputFormat, command, area, message, hint string) int {
	if format == contract.FormatJSON {
		writeErrorBody(stderr, command, exitFailed, usageCode(area, message), message, false)
		return exitFailed
	}
	printf(stderr, "retriever: %s\n", message)
	if hint != "" {
		printf(stderr, "Use '%s' for usage.\n", hint)
	}
	return exitFailed
}

// reportPanic prints the internal failure of a recovered panic. It never prints a stack trace, because a trace is not part
// of the interface (CLI convention 001). The caller exits with status 2.
func reportPanic(stderr io.Writer, format contract.OutputFormat, command string) {
	const message = "an internal failure stopped the command"
	if format == contract.FormatJSON {
		writeErrorBody(stderr, command, exitFailed, "retriever.panic", message, false)
		return
	}
	printf(stderr, "retriever: %s (retriever.panic)\n", message)
}

// errorBody is the one failure shape every command writes in JSON mode (CLI convention 004 and the tiers record, item 2).
// The field order is fixed, so a caller can read it as a stable document.
type errorBody struct {
	SchemaVersion int         `json:"schemaVersion"`
	Command       string      `json:"command"`
	ExitCode      int         `json:"exitCode"`
	Error         errorDetail `json:"error"`
}

// errorDetail is the error object of the failure body.
type errorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

// writeErrorBody writes the failure body to w as one JSON line.
func writeErrorBody(w io.Writer, command string, status int, code, message string, retry bool) {
	//nolint:errcheck // the pipeWatch that Run wraps w in records a failed write.
	_ = writeJSON(w, errorBody{
		SchemaVersion: schemaVersion,
		Command:       command,
		ExitCode:      status,
		Error:         errorDetail{Code: code, Message: message, Retryable: retry},
	})
}

// usageCode returns the code of a usage mistake: retriever.<area>.<reason>, where the reason follows from the message.
func usageCode(area, message string) string {
	reason := "invalid_argument"
	switch {
	case strings.HasPrefix(message, "unrecognized argument"):
		reason = "unrecognized_argument"
	case strings.HasPrefix(message, "missing"):
		reason = "missing_argument"
	case strings.HasPrefix(message, "--output"):
		reason = "invalid_output"
	case strings.HasPrefix(message, "--color"):
		reason = "invalid_color"
	case strings.Contains(message, "subcommand"):
		reason = "no_subcommand"
	}
	return "retriever." + area + ".usage_" + reason
}
