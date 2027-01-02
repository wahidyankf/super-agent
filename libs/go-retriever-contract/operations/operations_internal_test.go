package operations

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

var toolPattern = regexp.MustCompile(`^[a-z]+(_[a-z]+)*$`)

// rowOf returns the catalog row of id, failing the test when the catalog does not hold it.
func rowOf(t *testing.T, id contract.OperationID) Row {
	t.Helper()
	row, ok := Lookup(id)
	if !ok {
		t.Fatalf("the catalog holds no row for %s", id)
	}
	return row
}

// stageAReads() is every read of stage a: the seven built reads of part 1, the thirty-one reads of part 2a, the eighteen
// reads of part 2b, then the ten further reads of part 2b. The order is the catalog order. The vault
// export (documents.export) is not a row, so it is not here.
func stageAReads() []contract.OperationID {
	return []contract.OperationID{
		contract.OpCollectionsList, contract.OpCollectionsInfo, contract.OpCollectionsDocuments,
		contract.OpDocumentsGet, contract.OpDocumentsList, contract.OpDocumentsSearch, contract.OpAuthWhoami,
		contract.OpDocumentsArchived, contract.OpDocumentsChildren, contract.OpDocumentsDeleted, contract.OpDocumentsDrafts,
		contract.OpDocumentsGroupMemberships, contract.OpDocumentsInsights, contract.OpDocumentsMemberships,
		contract.OpDocumentsSearchTitles, contract.OpDocumentsUsers, contract.OpDocumentsViewed,
		contract.OpCollectionsMemberships, contract.OpCollectionsGroupMembers,
		contract.OpCommentsGet, contract.OpCommentsList,
		contract.OpRevisionsExport, contract.OpRevisionsGet, contract.OpRevisionsList,
		contract.OpSharesGet, contract.OpSharesList,
		contract.OpUsersGet, contract.OpUsersList,
		contract.OpGroupsGet, contract.OpGroupsList, contract.OpGroupsMembers,
		contract.OpTemplatesGet, contract.OpTemplatesList,
		contract.OpPinsGet, contract.OpPinsList, contract.OpStarsList,
		contract.OpSubscriptionsGet, contract.OpSubscriptionsList,
		contract.OpAccessRequestsGet, contract.OpAttachmentsList, contract.OpEmojisGet, contract.OpEmojisList,
		contract.OpEventsList, contract.OpFileOperationsGet, contract.OpFileOperationsList,
		contract.OpGroupMembershipsList, contract.OpInstallationGet, contract.OpNotificationsList,
		contract.OpOAuthAuthenticationsList, contract.OpReactionsList, contract.OpRelationshipsGet,
		contract.OpRelationshipsList, contract.OpSearchesList, contract.OpSuggestionsMention,
		contract.OpUserMembershipsList, contract.OpViewsList,
		contract.OpAPIKeysList, contract.OpAuthenticationProvidersGet, contract.OpAuthenticationProvidersList,
		contract.OpImportsGet, contract.OpImportsList, contract.OpIntegrationsGet, contract.OpIntegrationsList,
		contract.OpOAuthClientsGet, contract.OpOAuthClientsList, contract.OpWebhookSubscriptionsList,
	}
}

// stageBWrites() is the seven documents writes of stage b, class W, in catalog order. They follow the
// stage a reads.
func stageBWrites() []contract.OperationID {
	return []contract.OperationID{
		contract.OpDocumentsCreate, contract.OpDocumentsDuplicate, contract.OpDocumentsMove, contract.OpDocumentsRestore,
		contract.OpDocumentsTemplatize, contract.OpDocumentsUnpublish, contract.OpDocumentsUpdate,
		contract.OpCollectionsCreate, contract.OpCollectionsDuplicate, contract.OpCollectionsExport, contract.OpCollectionsMove,
		contract.OpCollectionsRestore, contract.OpCollectionsUpdate,
		contract.OpCommentsCreate, contract.OpCommentsUpdate, contract.OpCommentsResolve, contract.OpCommentsUnresolve,
		contract.OpCommentsAddReaction, contract.OpCommentsRemoveReaction,
		contract.OpAccessRequestsCreate,
		contract.OpRevisionsUpdate,
		contract.OpNotificationsUpdate, contract.OpNotificationsUpdateAll,
		contract.OpPinsCreate, contract.OpPinsDelete, contract.OpPinsUpdate,
		contract.OpSearchesDelete, contract.OpSearchesUpdate,
		contract.OpStarsCreate, contract.OpStarsDelete, contract.OpStarsUpdate,
		contract.OpSubscriptionsCreate, contract.OpSubscriptionsDelete,
		contract.OpTemplatesCreate, contract.OpTemplatesDuplicate, contract.OpTemplatesRestore, contract.OpTemplatesUpdate,
		contract.OpUserMembershipsUpdate,
		contract.OpUsersNotificationsSubscribe, contract.OpUsersNotificationsUnsubscribe,
	}
}

// TestCatalogHoldsEveryStageAReadInOrder checks that the catalog holds the built reads and the part 2a reads, once each,
// then the stage b writes, and nothing else (the admin reads and the stage 2b reads are not rows yet).
func TestCatalogHoldsEveryStageAReadInOrder(t *testing.T) {
	t.Parallel()

	outline := RowsOf(contract.KindOutline)
	got := make([]contract.OperationID, 0, len(outline))
	for _, r := range outline {
		got = append(got, r.ID)
	}
	want := append(append(slices.Clone(stageAReads()), stageBWrites()...), stageCIDs()...)
	if !slices.Equal(got, want) {
		t.Fatalf("catalog IDs = %v, want %v", got, want)
	}
}

// TestWriteToolNamesAreTheFixedNames checks the seven write tool names of stage b.
func TestWriteToolNamesAreTheFixedNames(t *testing.T) {
	t.Parallel()

	want := map[contract.OperationID]string{
		contract.OpDocumentsCreate:               "create_document",
		contract.OpDocumentsDuplicate:            "duplicate_document",
		contract.OpDocumentsMove:                 "move_document",
		contract.OpDocumentsRestore:              "restore_document",
		contract.OpDocumentsTemplatize:           "templatize_document",
		contract.OpDocumentsUnpublish:            "unpublish_document",
		contract.OpDocumentsUpdate:               "update_document",
		contract.OpCollectionsCreate:             "create_collection",
		contract.OpCollectionsDuplicate:          "duplicate_collection",
		contract.OpCollectionsExport:             "export_collection",
		contract.OpCollectionsMove:               "move_collection",
		contract.OpCollectionsRestore:            "restore_collection",
		contract.OpCollectionsUpdate:             "update_collection",
		contract.OpCommentsCreate:                "create_comment",
		contract.OpCommentsUpdate:                "update_comment",
		contract.OpCommentsResolve:               "resolve_comment",
		contract.OpCommentsUnresolve:             "unresolve_comment",
		contract.OpCommentsAddReaction:           "add_comment_reaction",
		contract.OpCommentsRemoveReaction:        "remove_comment_reaction",
		contract.OpAccessRequestsCreate:          "create_access_request",
		contract.OpRevisionsUpdate:               "update_revision",
		contract.OpNotificationsUpdate:           "update_notification",
		contract.OpNotificationsUpdateAll:        "update_all_notifications",
		contract.OpPinsCreate:                    "create_pin",
		contract.OpPinsDelete:                    "delete_pin",
		contract.OpPinsUpdate:                    "update_pin",
		contract.OpSearchesDelete:                "delete_search",
		contract.OpSearchesUpdate:                "update_search",
		contract.OpStarsCreate:                   "create_star",
		contract.OpStarsDelete:                   "delete_star",
		contract.OpStarsUpdate:                   "update_star",
		contract.OpSubscriptionsCreate:           "create_subscription",
		contract.OpSubscriptionsDelete:           "delete_subscription",
		contract.OpTemplatesCreate:               "create_template",
		contract.OpTemplatesDuplicate:            "duplicate_template",
		contract.OpTemplatesRestore:              "restore_template",
		contract.OpTemplatesUpdate:               "update_template",
		contract.OpUserMembershipsUpdate:         "update_user_membership",
		contract.OpUsersNotificationsSubscribe:   "subscribe_user_notifications",
		contract.OpUsersNotificationsUnsubscribe: "unsubscribe_user_notifications",
	}
	for id, tool := range want {
		if got := rowOf(t, id).Tool; got != tool {
			t.Errorf("%s tool = %q, want %q", id, got, tool)
		}
	}
}

// TestWritesFollowTheInventoryClass checks the CLI command and the effect of the collections and comments
// writes against the inventory (outline-api-operations.md, collections and comments tables). The creates, the duplicate,
// the export, and the add-reaction are additive; the move, the restore, the updates, the resolves, and the remove-reaction
// are updates. Each one is a write.
func TestWritesFollowTheInventoryClass(t *testing.T) {
	t.Parallel()

	want := map[contract.OperationID]struct {
		cli    string
		effect contract.Effect
	}{
		contract.OpCollectionsCreate:             {"outline collections create", contract.EffectAdditive},
		contract.OpCollectionsDuplicate:          {"outline collections duplicate", contract.EffectAdditive},
		contract.OpCollectionsExport:             {"outline collections export", contract.EffectAdditive},
		contract.OpCollectionsMove:               {"outline collections move", contract.EffectUpdate},
		contract.OpCollectionsRestore:            {"outline collections restore", contract.EffectUpdate},
		contract.OpCollectionsUpdate:             {"outline collections update", contract.EffectUpdate},
		contract.OpCommentsCreate:                {"outline comments create", contract.EffectAdditive},
		contract.OpCommentsUpdate:                {"outline comments update", contract.EffectUpdate},
		contract.OpCommentsResolve:               {"outline comments resolve", contract.EffectUpdate},
		contract.OpCommentsUnresolve:             {"outline comments unresolve", contract.EffectUpdate},
		contract.OpCommentsAddReaction:           {"outline comments add-reaction", contract.EffectAdditive},
		contract.OpCommentsRemoveReaction:        {"outline comments remove-reaction", contract.EffectUpdate},
		contract.OpAccessRequestsCreate:          {"outline access-requests create", contract.EffectAdditive},
		contract.OpRevisionsUpdate:               {"outline revisions update", contract.EffectUpdate},
		contract.OpNotificationsUpdate:           {"outline notifications update", contract.EffectUpdate},
		contract.OpNotificationsUpdateAll:        {"outline notifications update-all", contract.EffectUpdate},
		contract.OpPinsCreate:                    {"outline pins create", contract.EffectAdditive},
		contract.OpPinsDelete:                    {"outline pins delete", contract.EffectUpdate},
		contract.OpPinsUpdate:                    {"outline pins update", contract.EffectUpdate},
		contract.OpSearchesDelete:                {"outline searches delete", contract.EffectUpdate},
		contract.OpSearchesUpdate:                {"outline searches update", contract.EffectUpdate},
		contract.OpStarsCreate:                   {"outline stars create", contract.EffectAdditive},
		contract.OpStarsDelete:                   {"outline stars delete", contract.EffectUpdate},
		contract.OpStarsUpdate:                   {"outline stars update", contract.EffectUpdate},
		contract.OpSubscriptionsCreate:           {"outline subscriptions create", contract.EffectAdditive},
		contract.OpSubscriptionsDelete:           {"outline subscriptions delete", contract.EffectUpdate},
		contract.OpTemplatesCreate:               {"outline templates create", contract.EffectAdditive},
		contract.OpTemplatesDuplicate:            {"outline templates duplicate", contract.EffectAdditive},
		contract.OpTemplatesRestore:              {"outline templates restore", contract.EffectUpdate},
		contract.OpTemplatesUpdate:               {"outline templates update", contract.EffectUpdate},
		contract.OpUserMembershipsUpdate:         {"outline user-memberships update", contract.EffectUpdate},
		contract.OpUsersNotificationsSubscribe:   {"outline users notifications-subscribe", contract.EffectAdditive},
		contract.OpUsersNotificationsUnsubscribe: {"outline users notifications-unsubscribe", contract.EffectAdditive},
	}
	for id, w := range want {
		r := rowOf(t, id)
		if r.CLI != w.cli || r.Effect != w.effect {
			t.Errorf("%s = (%q, %s), want (%q, %s)", id, r.CLI, r.Effect, w.cli, w.effect)
		}
	}
}

// TestEveryRowIsWellFormed checks the invariants a row must keep for the generated adapters to be correct.
func TestEveryRowIsWellFormed(t *testing.T) {
	t.Parallel()

	cli := map[string]bool{}
	tools := map[string]bool{}
	for _, row := range Rows() {
		kind, _ := row.Kind()
		if len(row.Path()) < 2 || row.Path()[0] != kind.String() {
			t.Errorf("%s: the CLI path %q must start with its kind %s", row.ID, row.CLI, kind)
		}
		if cli[row.CLI] {
			t.Errorf("%s: CLI path %q is listed twice", row.ID, row.CLI)
		}
		cli[row.CLI] = true
		assertRowTool(t, row, tools)
		if row.Summary == "" || row.Description == "" {
			t.Errorf("%s: a summary and a description are required", row.ID)
		}
		if row.Effect == "" {
			t.Errorf("%s: an effect is required", row.ID)
		}
		assertRowParams(t, row)
		assertRowFields(t, row)
	}
}

// assertRowTool checks the tool name of row, when it has one: the name matches the tool pattern and no earlier row
// in tools took it. It records the name in tools.
func assertRowTool(t *testing.T, row Row, tools map[string]bool) {
	t.Helper()
	if row.Tool == "" {
		return
	}
	if !toolPattern.MatchString(row.Tool) {
		t.Errorf("%s: tool name %q does not match ^[a-z]+(_[a-z]+)*$", row.ID, row.Tool)
	}
	if tools[row.Tool] {
		t.Errorf("%s: tool name %q is listed twice", row.ID, row.Tool)
	}
	tools[row.Tool] = true
}

// assertRowParams checks the parameters of row: each name once, each with help, and the positional one first.
func assertRowParams(t *testing.T, row Row) {
	t.Helper()
	names := map[string]bool{}
	for _, param := range row.Params {
		if names[param.Name] {
			t.Errorf("%s: parameter %s is listed twice", row.ID, param.Name)
		}
		names[param.Name] = true
		if param.Help == "" {
			t.Errorf("%s: parameter %s needs help", row.ID, param.Name)
		}
	}
	if row.Positional() != "" && row.Params[0].Name != row.Positional() {
		t.Errorf("%s: the positional parameter must be the first parameter", row.ID)
	}
}

// assertRowFields checks that the columns, the indent field, and the body field of row are fields of row, and that a
// list has a noun and columns.
func assertRowFields(t *testing.T, row Row) {
	t.Helper()
	if row.IsList() {
		if row.Noun == "" || len(row.Columns) == 0 {
			t.Errorf("%s: a list needs a noun and text columns", row.ID)
		}
		for _, c := range row.Columns {
			if !slices.Contains(row.Fields, c) {
				t.Errorf("%s: column %s is not a field", row.ID, c)
			}
		}
	}
	if row.Indent != "" && !slices.Contains(row.Fields, row.Indent) {
		t.Errorf("%s: indent field %s is not a field", row.ID, row.Indent)
	}
	if row.Body != "" && !slices.Contains(row.Fields, row.Body) {
		t.Errorf("%s: body field %s is not a field", row.ID, row.Body)
	}
}

func TestToolNamesMatchTheFixedNames(t *testing.T) {
	t.Parallel()

	want := map[contract.OperationID]string{
		contract.OpCollectionsList:       "list_collections",
		contract.OpCollectionsInfo:       "collection_info",
		contract.OpCollectionsDocuments:  "collection_tree",
		contract.OpDocumentsGet:          "get_document",
		contract.OpDocumentsList:         "list_documents",
		contract.OpDocumentsSearch:       "search_documents",
		contract.OpAuthWhoami:            "whoami",
		contract.OpDocumentsArchived:     "list_archived_documents",
		contract.OpDocumentsChildren:     "document_children",
		contract.OpDocumentsSearchTitles: "search_document_titles",
		contract.OpCommentsGet:           "get_comment",
		contract.OpSubscriptionsGet:      "get_subscription",
		contract.OpStarsList:             "list_stars",
	}
	for id, tool := range want {
		if got := rowOf(t, id).Tool; got != tool {
			t.Errorf("%s tool = %q, want %q", id, got, tool)
		}
	}
}

// TestRevisionsExportHasNoMCPTool checks that the revision export is a CLI command only. Its Markdown is the same as
// get_revision's text, cut into pages of a size the model should not read, so the MCP surface offers no tool for it
// (finding a2). The CLI command keeps it.
func TestRevisionsExportHasNoMCPTool(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpRevisionsExport)
	if row.Tool != "" {
		t.Fatalf("revisions.export tool = %q, want no MCP tool", row.Tool)
	}
	if row.CLI != "outline revisions export" {
		t.Fatalf("revisions.export CLI = %q, want the CLI command kept", row.CLI)
	}
}

func TestBindFillsDefaultsAndKeepsTheSetValues(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsList)
	args, err := Bind(row, map[string]any{"collectionId": "123e4567-e89b-12d3-a456-426614174000", "limit": "10"})
	if err != nil {
		t.Fatalf("Bind = %v", err)
	}
	if args.String("collectionId") != "123e4567-e89b-12d3-a456-426614174000" || args.Int("limit") != 10 || args.Int("offset") != 0 {
		t.Fatalf("values = collectionId %q limit %d offset %d", args.String("collectionId"), args.Int("limit"), args.Int("offset"))
	}
	defaults, err := Bind(row, nil)
	if err != nil {
		t.Fatalf("Bind(nil) = %v", err)
	}
	if defaults.Int("limit") != contract.DefaultPageLimit {
		t.Fatalf("default limit = %d, want %d", defaults.Int("limit"), contract.DefaultPageLimit)
	}
}

func TestBindAcceptsTypedAndTextValues(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsList)
	typed, err := Bind(row, map[string]any{"limit": float64(5), "offset": 3})
	if err != nil || typed.Int("limit") != 5 || typed.Int("offset") != 3 {
		t.Fatalf("typed numbers = %v, %+v", err, typed)
	}
	if _, err := Bind(row, map[string]any{"limit": "abc"}); !errors.Is(err, contract.ErrInvalidLimit) {
		t.Fatalf("a text limit that is not a number error = %v, want ErrInvalidLimit", err)
	}
}

func TestBindRefusesBadInputBeforeAnyCall(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		op   contract.OperationID
		raw  map[string]any
		want error
	}{
		{"a missing required argument", contract.OpDocumentsGet, nil, contract.ErrMissingArgument},
		{"a document ID with a dot", contract.OpDocumentsGet, map[string]any{"documentId": "a.b"}, contract.ErrInvalidDocumentID},
		{"a collection ID with a dot", contract.OpCollectionsInfo, map[string]any{"collectionId": "col.1"}, contract.ErrInvalidCollectionID},
		{"a urlId slug as a list collection", contract.OpDocumentsList, map[string]any{"collectionId": "col-1"}, contract.ErrInvalidCollectionID},
		{"a limit of zero", contract.OpDocumentsList, map[string]any{"limit": 0}, contract.ErrInvalidLimit},
		{"a limit above one hundred", contract.OpDocumentsList, map[string]any{"limit": 101}, contract.ErrInvalidLimit},
		{"a negative offset", contract.OpDocumentsList, map[string]any{"offset": -1}, contract.ErrInvalidOffset},
		{"a blank query", contract.OpDocumentsSearch, map[string]any{"query": "  "}, contract.ErrInvalidQuery},
		{"a query over 1000 characters", contract.OpDocumentsSearch, map[string]any{"query": strings.Repeat("q", 1001)}, contract.ErrInvalidQuery},
		{"an argument the row does not declare", contract.OpAuthWhoami, map[string]any{"email": "x"}, contract.ErrUnknownArgument},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			row := rowOf(t, testCase.op)
			if _, err := Bind(row, testCase.raw); !errors.Is(err, testCase.want) {
				t.Fatalf("Bind error = %v, want %v", err, testCase.want)
			}
		})
	}
}

func TestBindIgnoresTheSourceArgument(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpAuthWhoami)
	if _, err := Bind(row, map[string]any{"source": "outline"}); err != nil {
		t.Fatalf("source argument error = %v, want nil", err)
	}
}

func TestValidateRechecksTheArgumentsOfAnArgsValue(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsGet)
	args := contract.NewArgs(map[string]any{"documentId": "bad.id"})
	if err := Validate(row, args); !errors.Is(err, contract.ErrInvalidDocumentID) {
		t.Fatalf("Validate error = %v, want ErrInvalidDocumentID", err)
	}
	if err := Validate(row, contract.NewArgs(map[string]any{"documentId": "doc-1"})); err != nil {
		t.Fatalf("Validate of a valid value = %v", err)
	}
}

func TestBindSplitsAnIDListGivenAsText(t *testing.T) {
	t.Parallel()

	kind := Param{Name: "ids", Kind: KindIDList, Help: "ids"}
	got, err := convert(kind, "a,b,c")
	if err != nil {
		t.Fatalf("convert = %v", err)
	}
	if !slices.Equal(mustStrings(t, got), []string{"a", "b", "c"}) {
		t.Fatalf("list = %v", got)
	}
}

func TestSupportsTheOutlineKindForEveryRow(t *testing.T) {
	t.Parallel()

	for _, r := range RowsOf(contract.KindOutline) {
		if !Supports(contract.KindOutline, r) {
			t.Errorf("%s is not supported by the outline kind", r.ID)
		}
	}
}

// TestBindChoosesExactlyOneOfARowsNamedArguments checks the rule of a row that selects one target from two arguments:
// one of them must be set, and never both.
func TestBindChoosesExactlyOneOfARowsNamedArguments(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpSubscriptionsGet)
	cases := []struct {
		name string
		raw  map[string]any
		want error
	}{
		{"a document target", map[string]any{"documentId": "doc-1"}, nil},
		{"a collection target", map[string]any{"collectionId": "123e4567-e89b-12d3-a456-426614174000"}, nil},
		{"no target", nil, contract.ErrExactlyOneArgument},
		{"both targets", map[string]any{"documentId": "doc-1", "collectionId": "123e4567-e89b-12d3-a456-426614174000"}, contract.ErrExactlyOneArgument},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			args, err := Bind(row, testCase.raw)
			if !errors.Is(err, testCase.want) {
				t.Fatalf("Bind error = %v, want %v", err, testCase.want)
			}
			if testCase.want == nil && args.String("event") != "documents.update" {
				t.Fatalf("the event default = %q, want documents.update", args.String("event"))
			}
		})
	}
}

// mustStrings returns value as a list of text, and fails the test when it is not one.
func mustStrings(t *testing.T, value any) []string {
	t.Helper()
	list, ok := value.([]string)
	if !ok {
		t.Fatalf("value = %#v, want a list of text", value)
	}
	return list
}
