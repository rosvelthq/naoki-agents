package assistantwrites

import (
	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

type toolBinding struct {
	svc       *service
	accountID string
	// scope is set only for session tools: it pins ticket writes to the
	// session's own ticket and project. Nil everywhere else (chat, agentic),
	// where the caller already passes explicit ids.
	scope *interfaces.SessionToolScope
}

func (s *service) Tools(accountID string) []agentloopsvc.Tool {
	if accountID == "" {
		panic("assistant writes: account id is required")
	}
	b := toolBinding{svc: s, accountID: accountID}
	return []agentloopsvc.Tool{
		// Interaction
		&askUserTool{b},
		&suggestActionsTool{b},
		// Tickets
		&createTicketTool{b},
		&updateTicketTool{b},
		&transitionTicketTool{b},
		&deleteTicketTool{b},
		// Projects
		&createProjectTool{b},
		&updateProjectTool{b},
		&deleteProjectTool{b},
		&listProjectsTool{b},
		// Templates (search + multi-repo add only; there is no manual
		// create-from-template shortcut — full products go through the plan).
		&searchTemplatesTool{b},
		// GitHub connection
		&connectGitHubTool{b},
		&listGitHubInstallationsTool{b},
		&listGitHubRepositoriesTool{b},
		&createProjectFromRepositoryTool{b},
		// VCS repo links (Advanced mode playground)
		&listProjectReposTool{b},
		&linkRepoToProjectTool{b},
		&addTemplateRepoToProjectTool{b},
		// Agents
		&createAgentTool{b},
		&updateAgentTool{b},
		&deleteAgentTool{b},
		&listAgentsTool{b},
		&linkSkillTool{b},
		&unlinkSkillTool{b},
		// Directives
		&createDirectiveTool{b},
		&updateDirectiveTool{b},
		&deleteDirectiveTool{b},
		&listDirectivesTool{b},
		&createSkillTool{b},
		&updateSkillTool{b},
		&deleteSkillTool{b},
		&listSkillsTool{b},
		// MCP servers
		&listMCPServersTool{b},
		&configureMCPServerTool{b},
		&deleteMCPServerTool{b},
		&linkMCPServerTool{b},
		&unlinkMCPServerTool{b},
		&connectMCPServerTool{b},
		// Playground canvases (Advanced mode)
		&showDesignCanvasTool{b},
		&showBackendCanvasTool{b},
		&showWebResearchTool{b},
	}
}

func (s *service) InteractionTools(accountID string) []agentloopsvc.Tool {
	if accountID == "" {
		panic("assistant writes: account id is required")
	}
	b := toolBinding{svc: s, accountID: accountID}
	return []agentloopsvc.Tool{
		&askUserTool{b},
	}
}

// SessionTools is the write surface of an interactive session. A session owns a
// ticket inside one project, so it gets to author that project's work — edit its
// own ticket, file follow-up tickets — and to shape how the org's agents run:
// create agents, write skills, wire skills onto agents. What it does not get is
// the org-wide PM surface (projects, other trackers, deletes, MCP catalogs):
// those belong to chat, where the user is steering the whole organization.
func (s *service) SessionTools(accountID string, scope interfaces.SessionToolScope) []agentloopsvc.Tool {
	if accountID == "" {
		panic("assistant writes: account id is required")
	}
	b := toolBinding{svc: s, accountID: accountID, scope: &scope}
	return []agentloopsvc.Tool{
		// Interaction
		&askUserTool{b},
		// Tickets — scoped to this session's ticket and project
		&createTicketTool{b},
		&updateTicketTool{b},
		// Agents (organization scoped by the resolving scope)
		&createAgentTool{b},
		&updateAgentTool{b},
		&listAgentsTool{b},
		&linkSkillTool{b},
		&unlinkSkillTool{b},
		// Skills
		&createSkillTool{b},
		&updateSkillTool{b},
		&listSkillsTool{b},
	}
}

func (s *service) TicketTools(accountID string) []agentloopsvc.Tool {
	if accountID == "" {
		panic("assistant writes: account id is required")
	}
	b := toolBinding{svc: s, accountID: accountID}
	return []agentloopsvc.Tool{
		&transitionTicketTool{b},
		&updateTicketTool{b},
	}
}

// MCPTools is the organization MCP catalog surface. Chat already carries it
// inside Tools; session and agentic take it here because their base surfaces
// are narrower and they still need to reach the same org catalog.
func (s *service) MCPTools(accountID string) []agentloopsvc.Tool {
	if accountID == "" {
		panic("assistant writes: account id is required")
	}
	b := toolBinding{svc: s, accountID: accountID}
	return []agentloopsvc.Tool{
		&listMCPServersTool{b},
		&configureMCPServerTool{b},
		&deleteMCPServerTool{b},
		&linkMCPServerTool{b},
		&unlinkMCPServerTool{b},
		&connectMCPServerTool{b},
	}
}

// GitHubTools is the hosted-VCS connection surface: start a connection and read
// back the installations and repositories it exposes. Creating a project from a
// repository is not here — that stays org-level PM work, in Tools.
func (s *service) GitHubTools(accountID string) []agentloopsvc.Tool {
	if accountID == "" {
		panic("assistant writes: account id is required")
	}
	b := toolBinding{svc: s, accountID: accountID}
	return []agentloopsvc.Tool{
		&connectGitHubTool{b},
		&listGitHubInstallationsTool{b},
		&listGitHubRepositoriesTool{b},
	}
}
