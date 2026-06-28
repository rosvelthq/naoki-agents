package assistantwrites

import (
	"fmt"

	"naokiagents/service/core/application/library/ticketcontext"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

type toolBinding struct {
	svc       *service
	orgID     string
	accountID string
}

func (s *service) Tools(organizationID, accountID string) []agentloopsvc.Tool {
	if organizationID == "" {
		panic(fmt.Sprintf("assistant writes: %v", ticketcontext.ErrOrganizationIDRequired))
	}
	if accountID == "" {
		panic("assistant writes: account id is required")
	}
	b := toolBinding{svc: s, orgID: organizationID, accountID: accountID}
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

func (s *service) InteractionTools(organizationID, accountID string) []agentloopsvc.Tool {
	if organizationID == "" {
		panic(fmt.Sprintf("assistant writes: %v", ticketcontext.ErrOrganizationIDRequired))
	}
	if accountID == "" {
		panic("assistant writes: account id is required")
	}
	b := toolBinding{svc: s, orgID: organizationID, accountID: accountID}
	return []agentloopsvc.Tool{
		&askUserTool{b},
	}
}
