package link

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID, ProjectID, AccountID, ConnectionID, Slug, RemoteProjectID string
}
