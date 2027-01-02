package cli

import (
	"reflect"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// TestSplitGlobalsTakesDryRunAsASwitchAnywhere checks that --dry-run is a global switch, like the other global options,
// wherever it stands among the arguments, and that the other tokens stay in order.
func TestSplitGlobalsTakesDryRunAsASwitchAnywhere(t *testing.T) {
	t.Parallel()

	glob, rest, err := splitGlobals([]string{"outline", "documents", "delete", "d1", "--dry-run", "--source", "s"})
	if err != nil {
		t.Fatalf("splitGlobals: %v", err)
	}
	if !glob.dryRun {
		t.Fatal("dryRun = false, want true")
	}
	want := []string{"outline", "documents", "delete", "d1", "--source", "s"}
	if !reflect.DeepEqual(rest, want) {
		t.Fatalf("rest = %v, want %v", rest, want)
	}
}

// TestSplitGlobalsRefusesDryRunWithAValue checks that --dry-run is a switch, so a value after it is an error.
func TestSplitGlobalsRefusesDryRunWithAValue(t *testing.T) {
	t.Parallel()

	if _, _, err := splitGlobals([]string{"--dry-run=yes", "outline"}); err == nil {
		t.Fatal("splitGlobals accepted --dry-run=yes, want an error")
	}
}

// TestDryRunIsRefusedOnEveryCommandThatIsNotAWrite checks that a dry run of a read, or of a command that is not a
// catalog leaf, is a usage error, and that a dry run of a write is not.
func TestDryRunIsRefusedOnEveryCommandThatIsNotAWrite(t *testing.T) {
	t.Parallel()

	dry := globals{dryRun: true}
	if err := dryRunRefusal(dry, &leaf{write: false}); err == nil {
		t.Fatal("a dry run of a read was accepted, want a usage error")
	}
	if err := dryRunRefusal(dry, nil); err == nil {
		t.Fatal("a dry run of a command with no leaf was accepted, want a usage error")
	}
	if err := dryRunRefusal(dry, &leaf{write: true}); err != nil {
		t.Fatalf("a dry run of a write: %v, want none", err)
	}
	if err := dryRunRefusal(globals{}, &leaf{write: false}); err != nil {
		t.Fatalf("a read without --dry-run: %v, want none", err)
	}
}

// TestPlanArgsShowsOnlyValuesThatAreNotSensitive checks the redaction of a dry run: a credential-like name and any
// free text show no value, a URL shows only its host, and identifiers and switches show their values. The names
// come in the order the row declares them, and an argument that was not set is left out.
func TestPlanArgsShowsOnlyValuesThatAreNotSensitive(t *testing.T) {
	t.Parallel()

	row := operations.Row{
		ID:     contract.OpIntegrationsCreate,
		CLI:    "outline integrations create",
		Effect: contract.EffectAdditive,
		Params: []operations.Param{
			{Name: "url", Kind: operations.KindURL, Required: true},
			{Name: "code", Kind: operations.KindText, Required: true},
			{Name: "permanent", Kind: operations.KindBool},
			{Name: "reason", Kind: operations.KindReason},
			{Name: "documentId", Kind: operations.KindDocumentID},
		},
	}
	args := contract.NewArgs(map[string]any{
		"url":       "https://hooks.example.test/synthetic/path",
		"code":      "synthetic-code",
		"permanent": true,
		"reason":    "tidy up",
	})

	got := planArgs(row, args)
	want := []planArg{
		{Name: "url", Shown: true, Value: "hooks.example.test", HostOnly: true},
		{Name: "code", Shown: false},
		{Name: "permanent", Shown: true, Value: "true"},
		{Name: "reason", Shown: false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("planArgs = %+v, want %+v", got, want)
	}
}

// TestPlanDocumentIsVersionedAndMarksADryRun checks the JSON plan: it carries the schema version, says it is a dry run,
// and names the operation, its effect, and the source.
func TestPlanDocumentIsVersionedAndMarksADryRun(t *testing.T) {
	t.Parallel()

	row := operations.Row{
		ID:     contract.OpDocumentsDelete,
		CLI:    "outline documents delete",
		Effect: contract.EffectDestructive,
		Params: []operations.Param{{Name: "documentId", Kind: operations.KindDocumentID, Required: true}},
	}
	plan := sources.WritePlan{
		Operation: contract.OpDocumentsDelete,
		Effect:    contract.EffectDestructive,
		Source:    "example-outline",
		Args:      contract.NewArgs(map[string]any{"documentId": "d0c1d0c1-0000-4000-8000-000000000001"}),
	}

	doc := planDocument(row, plan)
	if doc.SchemaVersion != schemaVersion || !doc.DryRun {
		t.Fatalf("planDocument = %+v, want the schema version and dry_run true", doc)
	}
	if doc.Operation != string(contract.OpDocumentsDelete) || doc.Command != "outline documents delete" {
		t.Fatalf("operation and command = %q and %q", doc.Operation, doc.Command)
	}
	if doc.Effect != "destructive" || doc.Source != "example-outline" {
		t.Fatalf("effect and source = %q and %q", doc.Effect, doc.Source)
	}
}
