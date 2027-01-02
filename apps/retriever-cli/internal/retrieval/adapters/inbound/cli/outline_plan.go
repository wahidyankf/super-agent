package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// dryRunRefusal refuses --dry-run on a command that is not a write. A dry run plans a change, so a read has nothing to
// plan, and a command that is not a catalog leaf has no change at all.
func dryRunRefusal(glob globals, lf *leaf) error {
	if !glob.dryRun {
		return nil
	}
	if lf == nil || !lf.write {
		return usageError{msg: "--dry-run applies only to write commands"}
	}
	return nil
}

// planArg is one argument of a dry run. Its value is shown only when Shown is true. A URL shows its host alone, with
// HostOnly set, and every other value that is not an identifier, a switch, a number, or a choice stays hidden.
type planArg struct {
	Name     string `json:"name"`
	Shown    bool   `json:"shown"`
	Value    string `json:"value,omitempty"`
	HostOnly bool   `json:"host_only,omitempty"`
}

// planDoc is the versioned document of a dry run. It names what the change would do and sends nothing.
type planDoc struct {
	SchemaVersion int       `json:"schemaVersion"`
	DryRun        bool      `json:"dry_run"`
	Command       string    `json:"command"`
	Operation     string    `json:"operation"`
	Effect        string    `json:"effect"`
	Source        string    `json:"source"`
	Arguments     []planArg `json:"arguments"`
	// ConfirmationRequired says a real run needs --confirm with the target. ConfirmTarget names the target, never its value.
	ConfirmationRequired bool   `json:"confirmation_required"`
	ConfirmTarget        string `json:"confirm_target,omitempty"`
}

// runPlan prints the plan of one write without sending it. It exits 0, whether the change would be allowed or not, as
// long as its arguments and its source are valid: a plan that is read-only and a plan with the wrong source are both
// reported by the same checks a real change runs.
func runPlan(inv *invocation, row operations.Row, kind contract.SourceKind) error {
	rtm := inv.rt
	service, err := rtm.outlineWiring()
	if err != nil {
		return withKind(kind, err)
	}
	plan, err := sources.PlanWrite(context.Background(), service, row.ID, sourceArg(inv), rawArgs(inv, row))
	if err != nil {
		return withKind(kind, err)
	}
	doc := planDocument(row, plan)
	if rtm.format == contract.FormatJSON {
		return writeJSON(rtm.stdout, doc)
	}
	writePlanText(rtm.stdout, doc)
	return nil
}

// planDocument builds the plan document of one write from its row and its prepared plan.
func planDocument(row operations.Row, plan sources.WritePlan) planDoc {
	doc := planDoc{
		SchemaVersion: schemaVersion,
		DryRun:        true,
		Command:       row.CLI,
		Operation:     string(plan.Operation),
		Effect:        string(plan.Effect),
		Source:        plan.Source,
		Arguments:     planArgs(row, plan.Args),
	}
	if row.Effect == contract.EffectDestructive {
		doc.ConfirmationRequired = true
		doc.ConfirmTarget = confirmTargetName(row)
	}
	return doc
}

// writePlanText prints a plan for a person: it says that nothing was sent, then the command, the operation, the effect,
// the source, and each argument with its value when the value is shown.
func writePlanText(out io.Writer, doc planDoc) {
	printf(out, "dry run: no request was sent\n")
	printf(out, "command: %s\n", doc.Command)
	printf(out, "operation: %s\n", doc.Operation)
	printf(out, "effect: %s\n", doc.Effect)
	printf(out, "source: %s\n", doc.Source)
	if doc.ConfirmationRequired {
		printf(out, "confirmation: required; --confirm must equal %s\n", confirmPhrase(doc.ConfirmTarget))
	} else {
		printf(out, "confirmation: not required\n")
	}
	if len(doc.Arguments) == 0 {
		printf(out, "arguments: none\n")
		return
	}
	printf(out, "arguments:\n")
	for _, arg := range doc.Arguments {
		switch {
		case !arg.Shown:
			printf(out, "  %s: (value not shown)\n", arg.Name)
		case arg.HostOnly:
			printf(out, "  %s: host %s\n", arg.Name, arg.Value)
		default:
			printf(out, "  %s: %s\n", arg.Name, arg.Value)
		}
	}
}

// planArgs returns the arguments of a plan in the order the row declares them, leaving out the ones that were not set.
func planArgs(row operations.Row, args contract.Args) []planArg {
	values := args.Values()
	out := make([]planArg, 0, len(row.Params))
	for _, param := range row.Params {
		val, ok := values[param.Name]
		if !ok {
			continue
		}
		out = append(out, planArgFor(param, val))
	}
	return out
}

// planArgFor decides what a dry run shows of one argument. A credential-like name shows nothing. A URL shows its host.
// An identifier, a switch, a number, or a choice shows its value. Free text, names, and every other kind show nothing.
func planArgFor(param operations.Param, val any) planArg {
	arg := planArg{Name: param.Name}
	if isCredentialName(param.Name) {
		return arg
	}
	if param.Kind == operations.KindURL {
		if host, ok := hostOf(fmt.Sprint(val)); ok {
			return planArg{Name: param.Name, Shown: true, Value: host, HostOnly: true}
		}
		return arg
	}
	if showsValue(param.Kind) {
		arg.Shown = true
		arg.Value = plainValue(val)
	}
	return arg
}

// showsValue reports whether a dry run shows the value of a parameter of the kind: identifiers, switches, numbers, and
// choices, which carry no secret and no personal text.
func showsValue(kind operations.Kind) bool {
	shown := []operations.Kind{
		operations.KindID, operations.KindCollectionID, operations.KindDocumentID, operations.KindCollectionUUID,
		operations.KindShareID, operations.KindUUID, operations.KindUUIDList, operations.KindIDList,
		operations.KindBool, operations.KindEnum, operations.KindEnumList, operations.KindInt, operations.KindLimit,
		operations.KindOffset,
	}
	return slices.Contains(shown, kind)
}

// isCredentialName reports whether a parameter name says it holds a secret or a code that proves the caller's right.
func isCredentialName(name string) bool {
	lower := strings.ToLower(name)
	for _, word := range []string{"code", "secret", "token", "password", "key", "credential"} {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// hostOf returns the host of an HTTPS URL, or false when the text is not one. The URL's path, query, and fragment are
// never returned.
func hostOf(raw string) (string, bool) {
	rest, ok := strings.CutPrefix(raw, "https://")
	if !ok {
		return "", false
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	return rest, rest != ""
}

// plainValue returns the text of a value that a dry run shows.
func plainValue(val any) string {
	switch typed := val.(type) {
	case string:
		return typed
	case []string:
		return strings.Join(typed, ",")
	default:
		return fmt.Sprint(typed)
	}
}
