package send

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	AccountID      string
	ConversationID string
	Content        string
	Model          string
	Mode           string
	LeaseID        string
}
