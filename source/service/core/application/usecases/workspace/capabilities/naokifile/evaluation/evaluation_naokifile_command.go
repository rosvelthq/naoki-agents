package evaluation

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID string
	// OrganizationID is the organization of the job; the agent reads and writes
	// memory for it.
	OrganizationID string
	Attempt        int
	Payload        []byte
}
