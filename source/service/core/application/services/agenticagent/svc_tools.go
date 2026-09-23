package agenticagent

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/sessionworkspace"
	agentlooptools "naokiagents/service/core/application/library/tools"
	gitdiff "naokiagents/service/core/application/library/tools/namespaces/git/gitdiff"
	gitensuretool "naokiagents/service/core/application/library/tools/namespaces/git/gitensure"
	gitlog "naokiagents/service/core/application/library/tools/namespaces/git/gitlog"
	gitstatus "naokiagents/service/core/application/library/tools/namespaces/git/gitstatus"
	"naokiagents/service/core/application/library/tools/namespaces/mcp"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

// tools assembles the agentic toolset (D-14: capabilities plug in as tools):
// reads over tickets/threads (cross-ticket per D-13), ticket mutations
// (transition, update/reassign), the organization MCP and GitHub catalogs,
// web lookups, read-only git over the ticket's environment, pipeline job
// dispatch, and ask_user.
func (s *service) tools(req interfaces.AgenticAgentTurnRequest) []agentloopsvc.Tool {
	tools := s.reads.Tools()
	tools = append(tools, s.writes.InteractionTools(req.AccountID)...)
	tools = append(tools, s.writes.TicketTools(req.AccountID)...)
	if req.AccountID != "" {
		tools = append(tools, s.writes.MCPTools(req.AccountID)...)
		tools = append(tools, s.writes.GitHubTools(req.AccountID)...)
	}
	if s.webSearch != nil {
		tools = append(tools, websearch.New(s.webSearch))
	}
	if s.webFetch != nil {
		tools = append(tools, webfetch.New(s.webFetch))
	}
	if s.mcpProvider != nil && s.mcpServers != nil {
		orgID := ""
		if req.Ticket != nil {
			orgID = req.Ticket.OrganizationID
		}
		tools = append(tools, mcp.Tools(s.mcpProvider, s.mcpServers, orgID, req.ProjectID)...)
	}
	tools = append(tools, s.gitReadTools(req)...)
	if s.dispatch != nil {
		tools = append(tools, &triggerExecutionTool{svc: s, ticket: req.Ticket})
	}
	return tools
}

// gitReadTools exposes the ticket's environment read-only. A mention-triggered
// turn must stay light, so it inspects whatever a session or an execution job
// already booted and never provisions its own: with no RUNNING environment the
// group is empty and each tool answers with the workspace-missing hint. Writing
// git tools (git_commit) stay out — commits belong to the surfaces that own the
// checkout and run the persist judge.
func (s *service) gitReadTools(req interfaces.AgenticAgentTurnRequest) []agentloopsvc.Tool {
	if s.envs == nil || s.ecosystems == nil || req.Ticket == nil {
		return nil
	}
	host := agentlooptools.NewHost(s.ecosystems, sessionworkspace.NewGroup(req.Ticket.ID, s.envs))
	return []agentloopsvc.Tool{
		gitstatus.New(host),
		gitdiff.New(host),
		gitlog.New(host),
		gitensuretool.New(host),
	}
}
