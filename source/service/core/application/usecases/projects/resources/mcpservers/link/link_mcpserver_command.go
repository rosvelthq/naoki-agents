package link

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	ProjectID string
	// Name is the org-unique server name to link to the project.
	Name string
}
