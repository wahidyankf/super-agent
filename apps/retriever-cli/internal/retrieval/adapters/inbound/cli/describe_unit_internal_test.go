package cli

import (
	"encoding/json"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// describedDocument is the JSON document of the describe command, as a test reads it.
type describedDocument struct {
	SchemaVersion int                `json:"schemaVersion"`
	Commands      []describedCommand `json:"commands"`
}

// describedCommand is one command of the describe document.
type describedCommand struct {
	Path       string          `json:"path"`
	Summary    string          `json:"summary"`
	Effect     string          `json:"effect"`
	Writes     bool            `json:"writes"`
	Positional []string        `json:"positional"`
	Flags      []describedFlag `json:"flags"`
}

// describedFlag is one flag of a described command.
type describedFlag struct {
	Name     string `json:"name"`
	Meta     string `json:"meta"`
	Help     string `json:"help"`
	Required bool   `json:"required"`
}

// describeJSON runs the describe command in JSON mode and returns its document.
func describeJSON(t *testing.T) describedDocument {
	t.Helper()
	var stdout, stderr strings.Builder
	if code := Run([]string{"--output", "json", "describe"}, Deps{Stdout: &stdout, Stderr: &stderr}); code != exitOK {
		t.Fatalf("describe = %d, stderr %q", code, stderr.String())
	}
	var doc describedDocument
	if err := json.Unmarshal([]byte(stdout.String()), &doc); err != nil {
		t.Fatalf("describe is not JSON: %v", err)
	}
	return doc
}

// TestDescribeHoldsEveryOutlineRowWithItsEffect is the contract test of describe: every Outline row of the catalog is a
// command of the document, with the row's effect, and it writes exactly when its effect is not a read.
func TestDescribeHoldsEveryOutlineRowWithItsEffect(t *testing.T) {
	t.Parallel()

	doc := describeJSON(t)
	if doc.SchemaVersion != schemaVersion {
		t.Fatalf("schemaVersion = %d, want %d", doc.SchemaVersion, schemaVersion)
	}
	byPath := map[string]describedCommand{}
	for _, c := range doc.Commands {
		byPath[c.Path] = c
	}
	for _, row := range operations.RowsOf(contract.KindOutline) {
		got, ok := byPath[row.CLI]
		if !ok {
			t.Errorf("describe has no command %q", row.CLI)
			continue
		}
		if got.Effect != string(row.Effect) {
			t.Errorf("%s effect = %q, want %q", row.CLI, got.Effect, row.Effect)
		}
		if got.Writes != (row.Effect != contract.EffectRead) {
			t.Errorf("%s writes = %v, want %v", row.CLI, got.Writes, row.Effect != contract.EffectRead)
		}
	}
}

// TestDescribeNamesThePositionalAndTheRequiredFlags checks the arguments and the required flags of one write.
func TestDescribeNamesThePositionalAndTheRequiredFlags(t *testing.T) {
	t.Parallel()

	doc := describeJSON(t)
	for _, entry := range doc.Commands {
		if entry.Path != "outline documents move" {
			continue
		}
		if len(entry.Positional) != 1 || entry.Positional[0] != "documentId" {
			t.Fatalf("positional = %v, want [documentId]", entry.Positional)
		}
		var found bool
		for _, f := range entry.Flags {
			if f.Name == "--parent-document-id" {
				found = true
				if f.Meta != "<uuid>" || f.Help == "" {
					t.Fatalf("parent flag = %+v", f)
				}
			}
		}
		if !found {
			t.Fatal("describe does not list --parent-document-id")
		}
		return
	}
	t.Fatal("describe has no outline documents move")
}

// TestDescribeTextListsEachCommand checks the text form: a command with its effect and its writes line.
func TestDescribeTextListsEachCommand(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder
	if code := Run([]string{"describe"}, Deps{Stdout: &stdout, Stderr: &stderr}); code != exitOK {
		t.Fatalf("describe text = %d, stderr %q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"outline documents move", "effect: update", "writes: true", "--parent-document-id"} {
		if !strings.Contains(out, want) {
			t.Errorf("describe text lacks %q", want)
		}
	}
}

// TestDescribeGivesALocalCommandNoCatalogEffect checks that a command with no catalog row says so, and writes nothing.
func TestDescribeGivesALocalCommandNoCatalogEffect(t *testing.T) {
	t.Parallel()

	doc := describeJSON(t)
	for _, c := range doc.Commands {
		if c.Path == "sources list" {
			if c.Effect != "none" || c.Writes {
				t.Fatalf("sources list effect = %q writes %v; want none and false", c.Effect, c.Writes)
			}
			return
		}
	}
	t.Fatal("describe has no sources list")
}

// TestDescribeRefusesAnArgument checks that describe takes no argument.
func TestDescribeRefusesAnArgument(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder
	if code := Run([]string{"describe", "extra"}, Deps{Stdout: &stdout, Stderr: &stderr}); code != exitFailed {
		t.Fatalf("describe extra = %d, want %d", code, exitFailed)
	}
}

// TestDescribeSaysWhatWritesMeans checks that the describe help says what the writes flag counts: a change to the source.
// The export commands write local files and report writes false, and the help must say so.
func TestDescribeSaysWhatWritesMeans(t *testing.T) {
	t.Parallel()

	for _, entry := range describeJSON(t).Commands {
		if entry.Path == "describe" {
			if !strings.Contains(entry.Summary, "export") {
				t.Fatalf("describe summary %q does not say what writes counts", entry.Summary)
			}
			return
		}
	}
	t.Fatal("describe has no describe command")
}
