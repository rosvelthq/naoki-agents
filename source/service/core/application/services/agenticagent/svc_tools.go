package agenticagent

import (
	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

// tools assembles the agentic toolset (D-14: capabilities plug in as tools):
// reads over tickets/threads (cross-ticket per D-13), ticket mutations
// (transition, update/reassign), pipeline job dispatch, and ask_user.
func (s *service) tools(req interfaces.AgenticAgentTurnRequest) []agentloopsvc.Tool {
	tools := s.reads.Tools()
	tools = append(tools, s.writes.InteractionTools(req.AccountID)...)
	tools = append(tools, s.writes.TicketTools(req.AccountID)...)
	if s.dispatch != nil {
		tools = append(tools, &triggerExecutionTool{svc: s, ticket: req.Ticket})
	}
	return tools
}
