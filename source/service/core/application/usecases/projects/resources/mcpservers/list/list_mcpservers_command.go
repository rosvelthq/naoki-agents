package list

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	// OrganizationID scopes the catalog and lets the use case read
	// connection facts for the computed status.
	OrganizationID string
}
