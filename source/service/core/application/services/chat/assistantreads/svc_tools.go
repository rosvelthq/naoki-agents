package assistantreads

import (
	"naokiagents/service/core/application/library/ticketcontext"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

type toolBinding struct {
	svc *service
}

func (b toolBinding) scope() ticketcontext.JobScope {
	return ticketcontext.JobScope{}
}

func (s *service) Tools() []agentloopsvc.Tool {
	b := toolBinding{svc: s}
	return []agentloopsvc.Tool{
		&getTicketTool{b},
		&listTicketsTool{b},
		&listThreadsTool{b},
		&getThreadTool{b},
		&listRelationsTool{b},
		&listActivityTool{b},
	}
}
