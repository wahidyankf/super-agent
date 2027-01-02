package mcp

import (
	"bytes"
	"testing"
)

// stageCHints is the expected hint pair of one MCP tool of stage c.
type stageCHints struct {
	destructive bool
	idempotent  bool
}

// stageCTools is the expected annotation of each of the 48 MCP tools of stage c, written out by hand from the rows
// (finding m3). The test reads no value from the catalog's annotation code, so a wrong predicate there cannot agree with
// itself. The rule applied: a destructive tool announces destructive and not idempotent; an update announces idempotent,
// because no stage c update repeats another change (the only non-idempotent update is in stage b); an additive tool is not
// idempotent, except shares.create, whose repeat answers the same share. No stage c tool is read-only.
//
//nolint:gochecknoglobals // a read-only fixture table the tests share; nothing assigns it after package load.
var stageCTools = map[string]stageCHints{
	// Updates: 18 tools, not destructive and idempotent.
	"add_document_group":                       {false, true},
	"add_document_user":                        {false, true},
	"add_collection_group":                     {false, true},
	"add_collection_user":                      {false, true},
	"activate_user":                            {false, true},
	"resend_user_invite":                       {false, true},
	"update_user":                              {false, true},
	"update_user_role":                         {false, true},
	"add_group_user":                           {false, true},
	"update_group":                             {false, true},
	"update_group_user":                        {false, true},
	"update_team":                              {false, true},
	"approve_access_request":                   {false, true},
	"start_authentication_provider_group_sync": {false, true},
	"update_authentication_provider":           {false, true},
	"cancel_import":                            {false, true},
	"update_oauth_client":                      {false, true},
	"update_share":                             {false, true},

	// Additive: 6 tools, not destructive; only create_share is idempotent (a repeat answers the same share).
	"export_collection_all": {false, false},
	"invite_users":          {false, false},
	"request_user_delete":   {false, false},
	"create_group":          {false, false},
	"request_team_delete":   {false, false},
	"create_share":          {false, true},

	// Destructive: 24 tools, destructive and not idempotent.
	"archive_document":            {true, false},
	"delete_document":             {true, false},
	"remove_document_group":       {true, false},
	"remove_document_user":        {true, false},
	"archive_collection":          {true, false},
	"delete_collection":           {true, false},
	"remove_collection_group":     {true, false},
	"remove_collection_user":      {true, false},
	"suspend_user":                {true, false},
	"delete_group":                {true, false},
	"remove_group_user":           {true, false},
	"dismiss_access_request":      {true, false},
	"delete_attachment":           {true, false},
	"delete_comment":              {true, false},
	"delete_emoji":                {true, false},
	"delete_file_operation":       {true, false},
	"delete_import":               {true, false},
	"delete_integration":          {true, false},
	"delete_oauth_authentication": {true, false},
	"delete_oauth_client":         {true, false},
	"delete_revision":             {true, false},
	"revoke_share":                {true, false},
	"delete_template":             {true, false},
	"delete_webhook_subscription": {true, false},
}

// stageCToolCount is the number of MCP tools of stage c, and allToolCount the number of tools the server lists in all,
// with list_sources.
const (
	stageCToolCount = 48
	allToolCount    = 165
)

// TestStageCToolsCarryTheHandWrittenHints lists the tools of an outline source and checks each stage c tool against the
// literal table: the table holds 48 tools, every one is listed, the listing holds 165 tools in all, and every stage c
// tool is not read-only, with the destructive and idempotent hints the table gives.
//
//nolint:cyclop // one flow checked step by step; each branch is one assertion on the result.
func TestStageCToolsCarryTheHandWrittenHints(t *testing.T) {
	t.Parallel()
	if len(stageCTools) != stageCToolCount {
		t.Fatalf("the table holds %d stage c tools, want %d", len(stageCTools), stageCToolCount)
	}
	svc := serviceWith(t, &fakeGateway{}, mustSource(t, "outline"))
	var logs bytes.Buffer
	res, err := connect(t, svc, &logs).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != allToolCount {
		t.Fatalf("the server lists %d tools, want %d with list_sources", len(res.Tools), allToolCount)
	}

	byName := map[string]bool{}
	offered := 0
	for _, tl2 := range res.Tools {
		byName[tl2.Name] = true
		want, stage := stageCTools[tl2.Name]
		if !stage {
			continue
		}
		offered++
		annot := tl2.Annotations
		if annot == nil {
			t.Errorf("%s: the tool carries no annotations", tl2.Name)
			continue
		}
		if annot.ReadOnlyHint {
			t.Errorf("%s: read-only is set, but every stage c tool changes the wiki", tl2.Name)
		}
		if annot.DestructiveHint == nil || *annot.DestructiveHint != want.destructive {
			t.Errorf("%s: destructiveHint = %v, want %v", tl2.Name, annot.DestructiveHint, want.destructive)
		}
		if annot.IdempotentHint != want.idempotent {
			t.Errorf("%s: idempotentHint = %v, want %v", tl2.Name, annot.IdempotentHint, want.idempotent)
		}
	}
	if offered != stageCToolCount {
		t.Errorf("the server offers %d stage c tools, want %d", offered, stageCToolCount)
	}
	for name := range stageCTools {
		if !byName[name] {
			t.Errorf("%s: the server offers no such tool", name)
		}
	}
}
