package assistantwrites

import (
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

type toolBinding struct {
	svc       *service
	accountID string
}

func (s *service) Tools(accountID string) []agentloopsvc.Tool {
	if accountID == "" {
		panic("assistant writes: account id is required")
	}
	b := toolBinding{svc: s, accountID: accountID}
	return []agentloopsvc.Tool{
		// Interaction
		&askUserTool{b},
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
		// Templates
		&searchTemplatesTool{b},
		&createProjectFromTemplateTool{b},
		// GitHub connection
		&connectGitHubTool{b},
		&listGitHubInstallationsTool{b},
		&listGitHubRepositoriesTool{b},
		&createProjectFromRepositoryTool{b},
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
