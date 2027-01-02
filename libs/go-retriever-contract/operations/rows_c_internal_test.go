package operations

import (
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// stageCRows is the expected shape of each stage c row of this slice.
// Each entry holds the operation, its CLI path, its MCP tool ("" for none), its effect, and whether it is critical.
var stageCRows = []struct {
	op     contract.OperationID
	cli    string
	tool   string
	effect contract.Effect
}{
	{contract.OpDocumentsAddGroup, "outline documents add-group", "add_document_group", contract.EffectUpdate},
	{contract.OpDocumentsAddUser, "outline documents add-user", "add_document_user", contract.EffectUpdate},
	{contract.OpDocumentsArchive, "outline documents archive", "archive_document", contract.EffectDestructive},
	{contract.OpDocumentsDelete, "outline documents delete", "delete_document", contract.EffectDestructive},
	{contract.OpDocumentsEmptyTrash, "outline documents empty-trash", "empty_trash", contract.EffectDestructive},
	{contract.OpDocumentsRemoveGroup, "outline documents remove-group", "remove_document_group", contract.EffectDestructive},
	{contract.OpDocumentsRemoveUser, "outline documents remove-user", "remove_document_user", contract.EffectDestructive},
	{contract.OpCollectionsAddGroup, "outline collections add-group", "add_collection_group", contract.EffectUpdate},
	{contract.OpCollectionsAddUser, "outline collections add-user", "add_collection_user", contract.EffectUpdate},
	{contract.OpCollectionsArchive, "outline collections archive", "archive_collection", contract.EffectDestructive},
	{contract.OpCollectionsDelete, "outline collections delete", "delete_collection", contract.EffectDestructive},
	{contract.OpCollectionsExportAll, "outline collections export-all", "export_collection_all", contract.EffectAdditive},
	{contract.OpCollectionsRemoveGroup, "outline collections remove-group", "remove_collection_group", contract.EffectDestructive},
	{contract.OpCollectionsRemoveUser, "outline collections remove-user", "remove_collection_user", contract.EffectDestructive},
	// Slice c2: the users, groups, and teams rows. The three critical ones have no tool.
	{contract.OpUsersActivate, "outline users activate", "activate_user", contract.EffectUpdate},
	{contract.OpUsersDelete, "outline users delete", "delete_user", contract.EffectDestructive},
	{contract.OpUsersInvite, "outline users invite", "invite_users", contract.EffectAdditive},
	{contract.OpUsersRequestDelete, "outline users request-delete", "request_user_delete", contract.EffectAdditive},
	{contract.OpUsersResendInvite, "outline users resend-invite", "resend_user_invite", contract.EffectUpdate},
	{contract.OpUsersSuspend, "outline users suspend", "suspend_user", contract.EffectDestructive},
	{contract.OpUsersUpdate, "outline users update", "update_user", contract.EffectUpdate},
	{contract.OpUsersUpdateRole, "outline users update-role", "update_user_role", contract.EffectUpdate},
	{contract.OpGroupsAddUser, "outline groups add-user", "add_group_user", contract.EffectUpdate},
	{contract.OpGroupsCreate, "outline groups create", "create_group", contract.EffectAdditive},
	{contract.OpGroupsDelete, "outline groups delete", "delete_group", contract.EffectDestructive},
	{contract.OpGroupsDeleteAll, "outline groups delete-all", "delete_all_groups", contract.EffectDestructive},
	{contract.OpGroupsRemoveUser, "outline groups remove-user", "remove_group_user", contract.EffectDestructive},
	{contract.OpGroupsUpdate, "outline groups update", "update_group", contract.EffectUpdate},
	{contract.OpGroupsUpdateUser, "outline groups update-user", "update_group_user", contract.EffectUpdate},
	{contract.OpTeamsDelete, "outline teams delete", "delete_team", contract.EffectDestructive},
	{contract.OpTeamsRequestDelete, "outline teams request-delete", "request_team_delete", contract.EffectAdditive},
	{contract.OpTeamsUpdate, "outline teams update", "update_team", contract.EffectUpdate},
	// Slice c3: the access requests, attachments, sign-in providers, comments, emojis, file operations, imports, and integrations
	// rows. The three critical ones, the provider delete and the two integration changes, have no tool.
	{contract.OpAccessRequestsApprove, "outline access-requests approve", "approve_access_request", contract.EffectUpdate},
	{contract.OpAccessRequestsDismiss, "outline access-requests dismiss", "dismiss_access_request", contract.EffectDestructive},
	{contract.OpAttachmentsDelete, "outline attachments delete", "delete_attachment", contract.EffectDestructive},
	{contract.OpAuthenticationProvidersDelete, "outline authentication-providers delete", "delete_authentication_provider", contract.EffectDestructive},
	{contract.OpAuthenticationProvidersStartGroupSync, "outline authentication-providers start-group-sync", "start_authentication_provider_group_sync", contract.EffectUpdate},
	{contract.OpAuthenticationProvidersUpdate, "outline authentication-providers update", "update_authentication_provider", contract.EffectUpdate},
	{contract.OpCommentsDelete, "outline comments delete", "delete_comment", contract.EffectDestructive},
	{contract.OpEmojisDelete, "outline emojis delete", "delete_emoji", contract.EffectDestructive},
	{contract.OpFileOperationsDelete, "outline file-operations delete", "delete_file_operation", contract.EffectDestructive},
	{contract.OpImportsCancel, "outline imports cancel", "cancel_import", contract.EffectUpdate},
	{contract.OpImportsDelete, "outline imports delete", "delete_import", contract.EffectDestructive},
	{contract.OpIntegrationsCreate, "outline integrations create", "create_integration", contract.EffectAdditive},
	{contract.OpIntegrationsDelete, "outline integrations delete", "delete_integration", contract.EffectDestructive},
	{contract.OpIntegrationsUpdate, "outline integrations update", "update_integration", contract.EffectUpdate},
	// Slice c4: the OAuth authorizations and clients, revisions, shares, templates, and webhook subscriptions rows. The
	// four critical ones, the two OAuth client changes and the two webhook changes, have no tool.
	{contract.OpOAuthAuthenticationsDelete, "outline oauth-authentications delete", "delete_oauth_authentication", contract.EffectDestructive},
	{contract.OpOAuthClientsCreate, "outline oauth-clients create", "create_oauth_client", contract.EffectAdditive},
	{contract.OpOAuthClientsDelete, "outline oauth-clients delete", "delete_oauth_client", contract.EffectDestructive},
	{contract.OpOAuthClientsRotateSecret, "outline oauth-clients rotate-secret", "rotate_oauth_client_secret", contract.EffectUpdate},
	{contract.OpOAuthClientsUpdate, "outline oauth-clients update", "update_oauth_client", contract.EffectUpdate},
	{contract.OpRevisionsDelete, "outline revisions delete", "delete_revision", contract.EffectDestructive},
	{contract.OpSharesCreate, "outline shares create", "create_share", contract.EffectAdditive},
	{contract.OpSharesRevoke, "outline shares revoke", "revoke_share", contract.EffectDestructive},
	{contract.OpSharesUpdate, "outline shares update", "update_share", contract.EffectUpdate},
	{contract.OpTemplatesDelete, "outline templates delete", "delete_template", contract.EffectDestructive},
	{contract.OpWebhookSubscriptionsCreate, "outline webhook-subscriptions create", "create_webhook_subscription", contract.EffectAdditive},
	{contract.OpWebhookSubscriptionsDelete, "outline webhook-subscriptions delete", "delete_webhook_subscription", contract.EffectDestructive},
	{contract.OpWebhookSubscriptionsUpdate, "outline webhook-subscriptions update", "update_webhook_subscription", contract.EffectUpdate},
}

// stageCIDs returns the operation IDs of the stage c rows of this slice, in catalog order.
func stageCIDs() []contract.OperationID {
	ids := make([]contract.OperationID, 0, len(stageCRows))
	for _, row := range stageCRows {
		ids = append(ids, row.op)
	}
	return ids
}

func TestStageCRowsHaveTheInventoryCliToolAndEffect(t *testing.T) {
	t.Parallel()

	for _, want := range stageCRows {
		row, ok := Lookup(want.op)
		if !ok {
			t.Fatalf("the catalog has no row %s", want.op)
		}
		if row.CLI != want.cli {
			t.Errorf("%s: CLI %q, want %q", want.op, row.CLI, want.cli)
		}
		if row.Tool != want.tool {
			t.Errorf("%s: tool %q, want %q", want.op, row.Tool, want.tool)
		}
		if row.Effect != want.effect {
			t.Errorf("%s: effect %s, want %s", want.op, row.Effect, want.effect)
		}
		if len(row.Fields) == 0 {
			t.Errorf("%s: no result fields", want.op)
		}
	}
}
