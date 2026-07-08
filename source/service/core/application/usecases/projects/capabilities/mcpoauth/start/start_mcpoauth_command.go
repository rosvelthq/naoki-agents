package start

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID      string
	OrganizationID string
	ProjectID      string
	Name           string
}
