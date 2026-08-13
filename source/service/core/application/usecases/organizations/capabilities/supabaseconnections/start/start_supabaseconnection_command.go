package start

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	AccountID      string
	DisplayName    string
	ConnectionID   string
	ReturnPath     string
}
