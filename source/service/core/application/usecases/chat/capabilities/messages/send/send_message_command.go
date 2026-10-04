package send

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID      string
	ConversationID string
	Content        string
	Model          string
	Mode           string
	LeaseID        string
	// ProjectID optionally scopes MCP tools to a project (its visible
	// servers). Empty uses org scope (is_org_scoped servers only).
	ProjectID       string
	AttachmentIDs   []string
	ClientMessageID string
	Detach          bool
}
