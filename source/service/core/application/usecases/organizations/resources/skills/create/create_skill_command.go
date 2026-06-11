package create

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	Name           string
	Description    string
	Content        string
}
