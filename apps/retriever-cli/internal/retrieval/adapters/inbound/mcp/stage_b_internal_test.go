package mcp

import (
	"bytes"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// stageBIdempotent is the expected idempotent hint of every write tool of stage b, written out by hand (finding A3). An
// additive row is not idempotent, an update is idempotent, and documents.update is not, because its append and patch
// modes repeat a different change. The test reads no value from the catalog's own annotation code, so a wrong predicate
// cannot agree with itself. The table holds the 40 write tools of stage b (inventory: stage b 40, class W).
//
//nolint:gochecknoglobals // a read-only fixture table the tests share; nothing assigns it after package load.
var stageBIdempotent = map[string]bool{
	"create_access_request":          false,
	"create_collection":              false,
	"duplicate_collection":           false,
	"export_collection":              false,
	"move_collection":                true,
	"restore_collection":             true,
	"update_collection":              true,
	"add_comment_reaction":           false,
	"create_comment":                 false,
	"remove_comment_reaction":        true,
	"resolve_comment":                true,
	"unresolve_comment":              true,
	"update_comment":                 true,
	"create_document":                false,
	"duplicate_document":             false,
	"move_document":                  true,
	"restore_document":               true,
	"templatize_document":            false,
	"unpublish_document":             true,
	"update_document":                false,
	"update_all_notifications":       true,
	"update_notification":            true,
	"create_pin":                     false,
	"delete_pin":                     true,
	"update_pin":                     true,
	"update_revision":                true,
	"delete_search":                  true,
	"update_search":                  true,
	"create_star":                    false,
	"delete_star":                    true,
	"update_star":                    true,
	"create_subscription":            false,
	"delete_subscription":            true,
	"create_template":                false,
	"duplicate_template":             false,
	"restore_template":               true,
	"update_template":                true,
	"update_user_membership":         true,
	"subscribe_user_notifications":   false,
	"unsubscribe_user_notifications": false,
}

// TestStageBWriteToolsCarryTheHintsOfTheirCatalogRows pins the MCP tools of stage b. Each of the 40 tools is a write row of
// the catalog, is listed by the server, and carries the hints the hand-written table gives: not read-only, never
// destructive, open to the world, and idempotent as the table says.
//
//nolint:cyclop // one flow checked step by step; each branch is one assertion on the result.
func TestStageBWriteToolsCarryTheHintsOfTheirCatalogRows(t *testing.T) {
	t.Parallel()
	svc := serviceWith(t, &fakeGateway{}, mustSource(t, "outline"))
	var logs bytes.Buffer
	res, err := connect(t, svc, &logs).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]*sdk.Tool{}
	for _, tl := range res.Tools {
		byName[tl.Name] = tl
	}

	writeTools := map[string]bool{}
	for _, row := range operations.RowsOf(contract.KindOutline) {
		if row.Effect != contract.EffectRead {
			writeTools[row.Tool] = true
		}
	}
	for name, wantIdempotent := range stageBIdempotent {
		if !writeTools[name] {
			t.Errorf("%s is in the table but the catalog has no write row with that tool", name)
			continue
		}
		tl, ok := byName[name]
		if !ok {
			t.Errorf("%s: the server lists no such tool", name)
			continue
		}
		a := tl.Annotations
		if a == nil || a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint || a.OpenWorldHint == nil ||
			!*a.OpenWorldHint || a.IdempotentHint != wantIdempotent {
			t.Errorf("%s: hints = %+v, want read-only false, destructive false, idempotent %v, open world true",
				name, a, wantIdempotent)
		}
	}
}
