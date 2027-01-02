package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// command is one node of the retriever command tree. A node either groups other commands (children) or is a leaf that
// runs an action (leaf).
type command struct {
	name     string
	summary  string
	children []*command
	leaf     *leaf
}

// leaf describes a runnable command: its usage line, positional arguments, flags, and the action to run once the
// arguments parse.
type leaf struct {
	usage      string
	positional []string
	variadic   bool
	flags      []flag
	// required lists the flags, by name such as "--out", that the command cannot run without. parse refuses a command line
	// that leaves one out, and names it.
	required []string
	// protocol marks a leaf whose standard output carries messages for a client, so the CLI keeps notes and help off that
	// stream.
	protocol bool
	// noMatch marks a catalog read whose empty result exits 1, as its row's NoMatch says.
	noMatch bool
	// write marks a leaf that changes the wiki, so a dry run of it is allowed.
	write bool
	// signals marks a leaf that ends with 130 on an interrupt and 143 on SIGTERM, so its help page lists both.
	signals bool
	// textFlags names the flags of a text kind on a write row; one of them may read the standard input when its value is "-".
	textFlags []string
	// listFlags names the flags of a list kind; each takes a JSON array in a values file as well as comma-joined text.
	listFlags []string
	// effect is the catalog effect of the row the leaf runs. A leaf with no row leaves it empty.
	effect string
	run    func(*invocation) error
}

// flag is a long option a leaf accepts. A switch has no meta; a valued flag has a placeholder such as <path> in meta.
type flag struct {
	name string
	meta string
	help string
}

// invocation is a leaf's parsed arguments, plus the runtime it runs against.
type invocation struct {
	rt         *runtime
	positional []string
	values     map[string]string
	switches   map[string]bool
	// dryRun is set when --dry-run was given: a write then plans its change and sends nothing.
	dryRun bool
}

func (c *command) child(name string) *command {
	for _, ch := range c.children {
		if ch.name == name {
			return ch
		}
	}
	return nil
}

// listsFlag reports whether the flag takes a list.
func (l *leaf) listsFlag(name string) bool {
	return slices.Contains(l.listFlags, name)
}

func (l *leaf) flagNamed(name string) *flag {
	for i := range l.flags {
		if l.flags[i].name == name {
			return &l.flags[i]
		}
	}
	return nil
}

// The usage mistakes that the parser finds. Each message names the token or the flag after the sentinel's text.
var (
	errUnrecognizedArgument = errors.New("unrecognized argument")
	errTakesNoValue         = errors.New("does not take a value")
	errMissingValue         = errors.New("missing value for")
	errMissingArguments     = errors.New("missing arguments")
	errProfileRepeated      = errors.New("the --profile flag takes one value")
)

// parse reads a leaf's tokens and checks their arity against the leaf's declaration.
func (l *leaf) parse(tokens []string) (*invocation, error) {
	inv, err := l.parseTokens(tokens)
	if err != nil {
		return nil, err
	}
	if err := l.checkArity(inv); err != nil {
		return nil, err
	}
	return inv, nil
}

// parseTokens reads a leaf's tokens without the arity check, so that a values file may still supply a missing argument.
// Long flags may appear anywhere; a bare "--" ends option parsing.
func (l *leaf) parseTokens(tokens []string) (*invocation, error) {
	inv := &invocation{values: map[string]string{}, switches: map[string]bool{}, rt: nil, positional: nil, dryRun: false}

	for idx := 0; idx < len(tokens); idx++ {
		tok := tokens[idx]
		if tok == "--" {
			inv.positional = append(inv.positional, tokens[idx+1:]...)
			break
		}
		if !strings.HasPrefix(tok, "-") || tok == "-" {
			inv.positional = append(inv.positional, tok)
			continue
		}
		last, err := l.readFlag(inv, tokens, idx)
		if err != nil {
			return nil, err
		}
		idx = last
	}
	return inv, nil
}

// readFlag reads the flag token at tokens[idx] into inv: a switch, or a flag with its value after "=" or in the next
// token. It returns the index of the last token it used.
func (l *leaf) readFlag(inv *invocation, tokens []string, idx int) (int, error) {
	tok := tokens[idx]
	name, value, hasValue := strings.Cut(tok, "=")
	flg := l.flagNamed(name)
	if flg == nil {
		return idx, fmt.Errorf("%w: %s", errUnrecognizedArgument, tok)
	}
	if flg.meta == "" {
		if hasValue {
			return idx, fmt.Errorf("%s %w", name, errTakesNoValue)
		}
		inv.switches[flg.name] = true
		return idx, nil
	}
	if !hasValue {
		next, err := nextValue(tokens, idx, name)
		if err != nil {
			return idx, err
		}
		idx++
		value = next
	}
	inv.values[flg.name] = value
	return idx, nil
}

// nextValue returns the token after tokens[idx], the value of the flag name. A flag at the end has no value.
func nextValue(tokens []string, idx int, name string) (string, error) {
	if idx+1 >= len(tokens) {
		return "", fmt.Errorf("%w %s", errMissingValue, name)
	}
	return tokens[idx+1], nil
}

// checkArity checks the positional arguments and the required flags of inv against the leaf's declaration.
func (l *leaf) checkArity(inv *invocation) error {
	need := len(l.positional)
	if !l.variadic && len(inv.positional) > need {
		return fmt.Errorf("%w: %s", errUnrecognizedArgument, inv.positional[need])
	}
	var missing []string
	if len(inv.positional) < need {
		missing = append(missing, angled(l.positional[len(inv.positional):]))
	}
	for _, name := range l.required {
		if _, given := inv.values[name]; !given {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: %s", errMissingArguments, strings.Join(missing, " "))
	}
	return nil
}

func angled(names []string) string {
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = "<" + n + ">"
	}
	return strings.Join(parts, " ")
}

// globals are the options accepted before, after, or between subcommand names.
type globals struct {
	output     string
	color      string
	catalog    string
	envFile    string
	connectors string
	profile    string
	// profileGiven reports whether --profile was passed, so a repeated flag is a usage error even when the values
	// match: one run takes exactly one profile.
	profileGiven bool
	version      bool
	help         bool
	// dryRun plans a write without sending it. It is a global switch, and a read command refuses it.
	dryRun bool
	// values is the path of the values file of the run, or "" for none.
	values string
}

// format returns the output format the --output flag selects. Text is the default, and json is the machine-readable mode.
func (g *globals) format() contract.OutputFormat {
	return formatFor(g.output)
}

// splitGlobals removes the global options from argv and returns what is left. A value that is missing is an error.
func splitGlobals(argv []string) (globals, []string, error) {
	var glob globals
	rest := make([]string, 0, len(argv))

	for idx := 0; idx < len(argv); idx++ {
		tok := argv[idx]
		if tok == "--" {
			rest = append(rest, argv[idx:]...)
			break
		}

		name, value, hasValue := strings.Cut(tok, "=")
		handled, next, err := glob.take(argv, idx, name, value, hasValue)
		if err != nil {
			return glob, nil, err
		}
		if !handled {
			rest = append(rest, tok)
			continue
		}
		idx = next
	}
	return glob, rest, nil
}

// take reads the global option at argv[idx] when name is one. It reports whether it did, and the index of the last token
// it used, which is after idx when the value came in the next token.
func (g *globals) take(argv []string, idx int, name, value string, hasValue bool) (bool, int, error) {
	switch name {
	case "-o", "--output", "--color", "--catalog", "--env-file", "--connectors-dir", "--profile", "--values":
		if !hasValue {
			next, err := nextValue(argv, idx, name)
			if err != nil {
				return true, idx, err
			}
			idx++
			value = next
		}
		return true, idx, g.set(name, value)
	case "-V", "--version":
		g.version = true
	case "-h", "--help":
		g.help = true
	case "--dry-run":
		if hasValue {
			return true, idx, fmt.Errorf("%s %w", name, errTakesNoValue)
		}
		g.dryRun = true
	default:
		return false, idx, nil
	}
	return true, idx, nil
}

// set stores the value of one valued global option. A second --profile is an error, even with the same value.
func (g *globals) set(name, value string) error {
	switch name {
	case "--color":
		g.color = value
	case "--catalog":
		g.catalog = value
	case "--env-file":
		g.envFile = value
	case "--connectors-dir":
		g.connectors = value
	case "--values":
		g.values = value
	case "--profile":
		if g.profileGiven {
			return errProfileRepeated
		}
		g.profileGiven = true
		g.profile = value
	default:
		g.output = value
	}
	return nil
}

// The literal words that several help rows and messages share.
const (
	toolName   = "retriever"
	helpFlags  = "-h, --help"
	helpText   = "show help"
	sourceName = "--source"
	idMeta     = "<id>"
)

// Exit statuses that every help page lists, with the meaning each one carries for the command.
//
//nolint:gochecknoglobals // read-only help rows; an array cannot be a constant.
var (
	statusCompleted = [2]string{"0", "the command completed"}
	statusNoMatch   = [2]string{"1", "the search matched no item; an empty result is still printed"}
	statusFailed    = [2]string{"2", "the command did not complete: a usage mistake, a configuration error, or a failed request"}
	statusTimedOut  = [2]string{"124", "a bounded wait elapsed before the command finished; the failure is retryable"}
	statusRefused   = [2]string{"125", "the environment refused before the command started, such as a port already in use"}
	statusInterrupt = [2]string{"130", "the session ended on an interrupt (SIGINT)"}
	statusTerm      = [2]string{"143", "the session ended on SIGTERM"}
)

// writeHelp prints the help page for c, whose full path is path.
func writeHelp(out io.Writer, path []string, cmd *command) {
	switch {
	case cmd.leaf != nil:
		printf(out, "USAGE: %s\n\n%s\n", cmd.leaf.usage, cmd.summary)
		if len(cmd.leaf.positional) > 0 {
			rows := make([][2]string, len(cmd.leaf.positional))
			for i, p := range cmd.leaf.positional {
				rows[i] = [2]string{"<" + p + ">", ""}
			}
			writeList(out, "ARGUMENTS", rows)
		}
		rows := make([][2]string, 0, len(cmd.leaf.flags)+1)
		for _, f := range cmd.leaf.flags {
			label := f.name
			if f.meta != "" {
				label += " " + f.meta
			}
			rows = append(rows, [2]string{label, f.help})
		}
		rows = append(rows, [2]string{helpFlags, helpText})
		writeList(out, "OPTIONS", rows)
		if len(cmd.children) > 0 {
			writeList(out, "SUBCOMMANDS", childRows(cmd))
		}
		writeList(out, "EXIT STATUS", exitRows(cmd))

	case len(path) == 1:
		printf(out, "USAGE: retriever <subcommand> [options]\n")
		writeList(out, "SUBCOMMANDS", childRows(cmd))
		writeList(out, "OPTIONS", globalOptionRows())
		writeList(out, "EXIT STATUS", exitRows(cmd))
		printf(out, "\nUse 'retriever <subcommand> --help' for more information on a subcommand.\n")

	default:
		printf(out, "USAGE: %s <subcommand> [options]\n\n%s\n", strings.Join(path, " "), cmd.summary)
		writeList(out, "SUBCOMMANDS", childRows(cmd))
		writeList(out, "OPTIONS", [][2]string{{helpFlags, helpText}})
		writeList(out, "EXIT STATUS", exitRows(cmd))
	}
}

// globalOptionRows lists the options the root accepts before any subcommand, with the value each one takes.
func globalOptionRows() [][2]string {
	return [][2]string{
		{"-o, --output <format>", "output format: text (default) or json; json prints one document with a schemaVersion field"},
		{"--color <when>", "colour control: auto (default), always, or never; the output carries no escape sequences either way"},
		{"--catalog <path>", "sources catalog file (default: RETRIEVER_CATALOG, ./sources.yml, or the user configuration folder)"},
		{"--env-file <path>", "env file on this machine holding source keys (default: RETRIEVER_ENV_FILE, ./.env.local, or the user configuration folder)"},
		{"--connectors-dir <path>", "folder of connector spec files (default: the connectors folder of the user configuration folder)"},
		{"--profile <name>", "active profile (default: RETRIEVER_PROFILE); with a profiles folder one profile is required, and explicit paths are refused"},
		{"--dry-run", "plan a write and send no request: print the change it would make; read commands refuse this option"},
		{"--values <file>", "read the flags and the arguments of the command from one JSON object in this file; a flag on the line too is refused"},
		{"-V, --version", "print the retriever version and the alpha notice, then exit"},
		{helpFlags, helpText},
	}
}

// exitRows returns the exit statuses a help page lists. Every command lists the statuses it can return, and a command that
// searches also lists 1 for an empty result (CLI convention 001 and 008).
func exitRows(cmd *command) [][2]string {
	rows := [][2]string{statusCompleted}
	if cmd.leaf != nil && cmd.leaf.noMatch {
		rows = append(rows, statusNoMatch)
	}
	rows = append(rows, statusFailed, statusTimedOut, statusRefused)
	if cmd.leaf != nil && cmd.leaf.signals {
		rows = append(rows, statusInterrupt, statusTerm)
	}
	return rows
}

func childRows(c *command) [][2]string {
	rows := make([][2]string, 0, len(c.children))
	for _, ch := range c.children {
		rows = append(rows, [2]string{ch.name, ch.summary})
	}
	return rows
}

func writeList(out io.Writer, heading string, rows [][2]string) {
	width := 0
	for _, r := range rows {
		width = max(width, len(r[0]))
	}
	printf(out, "\n%s:\n", heading)
	for _, r := range rows {
		if r[1] == "" {
			printf(out, "  %s\n", r[0])
			continue
		}
		printf(out, "  %-*s  %s\n", width, r[0], r[1])
	}
}
