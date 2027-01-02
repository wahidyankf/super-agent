package mcp

import (
	"log/slog"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// fixedClock is the clock of the test: the tools here never read the time, so a fixed one keeps the test hermetic.
func fixedClock() time.Time { return time.Unix(0, 0) }

// TestReadOnlyServerRegistersNoWriteTool checks the MCP switch: with read-only mode on, every write tool is left out and
// every read tool is still registered. With it off, the server offers the full catalog.
func TestReadOnlyServerRegistersNoWriteTool(t *testing.T) {
	t.Parallel()

	rows := operationTools(sources.Service{})
	writes := map[string]bool{}
	reads := 0
	for _, row := range rows {
		if isWrite(row) {
			writes[row.Tool] = true
			continue
		}
		reads++
	}
	if len(writes) == 0 || reads == 0 {
		t.Fatalf("the catalog holds %d writes and %d reads, want both", len(writes), reads)
	}

	logger := slog.New(slog.DiscardHandler)
	server := sdk.NewServer(&sdk.Implementation{Name: "retriever", Version: "test"}, nil)
	names := registerOperations(server, sources.Service{ReadOnly: true}, logger, fixedClock, nil)
	if len(names) != reads {
		t.Fatalf("read-only server registered %d tools, want the %d reads", len(names), reads)
	}
	for _, name := range names {
		if writes[name] {
			t.Fatalf("read-only server registered the write tool %q", name)
		}
	}

	all := registerOperations(sdk.NewServer(&sdk.Implementation{Name: "retriever", Version: "test"}, nil),
		sources.Service{}, logger, fixedClock, nil)
	if len(all) != len(rows) {
		t.Fatalf("writable server registered %d tools, want all %d", len(all), len(rows))
	}
}
