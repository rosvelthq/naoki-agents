package assistantreads

import (
	"fmt"

	"naokiagents/service/core/application/library/ticketcontext"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

type toolBinding struct {
	svc   *service
	orgID string
}

func (b toolBinding) scope() ticketcontext.JobScope {
	return ticketcontext.JobScope{OrganizationID: b.orgID}
}

func (s *service) Tools(organizationID string) []agentloopsvc.Tool {
	if organizationID == "" {
		panic(fmt.Sprintf("assistant reads: %v", ticketcontext.ErrOrganizationIDRequired))
	}
	b := toolBinding{svc: s, orgID: organizationID}
	return []agentloopsvc.Tool{
		&getTicketTool{b},
		&listTicketsTool{b},
		&listThreadsTool{b},
		&getThreadTool{b},
		&listRelationsTool{b},
		&listActivityTool{b},
	}
}
