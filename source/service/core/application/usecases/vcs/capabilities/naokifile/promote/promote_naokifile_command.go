package promote

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID       string
	ProjectID            string
	RepositoryID         string
	RevisionID           string
	RequestedByAccountID string
}
