package update

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	// Policy is the whole copy; models left out are disabled.
	Policy llmmodelpolicy.Policy
}
