package operations

import (
	"slices"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestEveryNewReadHasItsFixedToolName pins the MCP names of the eighteen part 2b reads and the ten admin reads, so a
// rename is a visible change.
func TestEveryNewReadHasItsFixedToolName(t *testing.T) {
	t.Parallel()

	want := map[contract.OperationID]string{
		contract.OpAccessRequestsGet:           "get_access_request",
		contract.OpAttachmentsList:             "list_attachments",
		contract.OpEmojisGet:                   "get_emoji",
		contract.OpEmojisList:                  "list_emojis",
		contract.OpEventsList:                  "list_events",
		contract.OpFileOperationsGet:           "get_file_operation",
		contract.OpFileOperationsList:          "list_file_operations",
		contract.OpGroupMembershipsList:        "list_group_memberships",
		contract.OpInstallationGet:             "get_installation",
		contract.OpNotificationsList:           "list_notifications",
		contract.OpOAuthAuthenticationsList:    "list_oauth_authentications",
		contract.OpReactionsList:               "list_reactions",
		contract.OpRelationshipsGet:            "get_relationship",
		contract.OpRelationshipsList:           "list_relationships",
		contract.OpSearchesList:                "list_searches",
		contract.OpSuggestionsMention:          "suggest_mentions",
		contract.OpUserMembershipsList:         "list_user_memberships",
		contract.OpViewsList:                   "list_views",
		contract.OpAPIKeysList:                 "list_api_keys",
		contract.OpAuthenticationProvidersGet:  "get_authentication_provider",
		contract.OpAuthenticationProvidersList: "list_authentication_providers",
		contract.OpImportsGet:                  "get_import",
		contract.OpImportsList:                 "list_imports",
		contract.OpIntegrationsGet:             "get_integration",
		contract.OpIntegrationsList:            "list_integrations",
		contract.OpOAuthClientsGet:             "get_oauth_client",
		contract.OpOAuthClientsList:            "list_oauth_clients",
		contract.OpWebhookSubscriptionsList:    "list_webhook_subscriptions",
	}
	for id, tool := range want {
		if got := rowOf(t, id).Tool; got != tool {
			t.Errorf("%s tool = %q, want %q", id, got, tool)
		}
	}
}

// TestSearchSourceIsNotNamedSource checks that the search list does not use the name source for its own filter. The
// name source is the Retriever source ID of --source and of the MCP source input, so the server's search source is
// searchSource in the catalog (its wire name stays source).
func TestSearchSourceIsNotNamedSource(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpSearchesList)
	if _, clash := row.Param("source"); clash {
		t.Fatal("searches.list must not declare a parameter named source")
	}
	if _, ok := row.Param("searchSource"); !ok {
		t.Fatal("searches.list must declare the parameter searchSource")
	}
}

// TestRelationshipsListNeedsExactlyOneDocument checks that relationships.list takes exactly one of documentId and
// reverseDocumentId, as the server requires.
func TestRelationshipsListNeedsExactlyOneDocument(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpRelationshipsList)
	if !slices.Equal(row.OneOf, []string{"documentId", "reverseDocumentId"}) {
		t.Fatalf("OneOf = %v, want documentId and reverseDocumentId", row.OneOf)
	}
}

// TestFileOperationsListIsReadButNeedsTheAdminRole records the owner decision 17: the class stays
// read, and the row says the server needs an admin user.
func TestFileOperationsListIsReadButNeedsTheAdminRole(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpFileOperationsList)
	if row.Effect != contract.EffectRead {
		t.Fatalf("file-operations.list effect = %v, want read", row.Effect)
	}
	if !strings.Contains(row.Description, "admin") {
		t.Fatalf("file-operations.list must say that the server needs an admin user, got %q", row.Description)
	}
}
