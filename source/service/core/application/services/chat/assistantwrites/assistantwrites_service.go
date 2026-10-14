package assistantwrites

import (
	"naokiagents/service/core/application/interfaces"
)

type service struct {
	deps Deps
}

var _ interfaces.AssistantWritesService = (*service)(nil)

// NewService builds the write-tools service. Required use cases must be set;
// optional integrations (InitializeRepo) may be nil.
func NewService(deps Deps) interfaces.AssistantWritesService {
	if deps.CreateTicket == nil || deps.CreateSession == nil || deps.UpdateTicket == nil || deps.DeleteTicket == nil {
		panic("assistant writes: ticket use cases are required")
	}
	// OrganizationID may be empty: the boot smoke resolves without an org, and
	// recordSpawn falls back to the request's organization.
	if deps.Permissions == nil || deps.Conversations == nil {
		panic("assistant writes: traceability dependencies are required")
	}
	if deps.Trackers == nil {
		panic("assistant writes: ticket tracker repository is required")
	}
	if deps.TicketMove == nil {
		panic("assistant writes: ticket move service is required")
	}
	if deps.CreateProject == nil || deps.UpdateProject == nil || deps.DeleteProject == nil || deps.ListProjects == nil {
		panic("assistant writes: project use cases are required")
	}
	if deps.Templates == nil {
		panic("assistant writes: template repository is required")
	}
	if deps.CreateAgent == nil || deps.UpdateAgent == nil || deps.DeleteAgent == nil ||
		deps.ListAgents == nil || deps.LinkSkill == nil || deps.UnlinkSkill == nil {
		panic("assistant writes: agent use cases are required")
	}
	if deps.CreateDirective == nil || deps.UpdateDirective == nil ||
		deps.DeleteDirective == nil || deps.ListDirectives == nil {
		panic("assistant writes: directive use cases are required")
	}
	if deps.CreateSkill == nil || deps.UpdateSkill == nil ||
		deps.DeleteSkill == nil || deps.ListSkills == nil {
		panic("assistant writes: skill use cases are required")
	}
	if deps.UpsertMCPServer == nil || deps.DeleteMCPServer == nil || deps.ListMCPServers == nil ||
		deps.LinkMCPServer == nil || deps.UnlinkMCPServer == nil {
		panic("assistant writes: mcp server use cases are required")
	}
	if deps.Log == nil {
		panic("assistant writes: logger is required")
	}
	return &service{deps: deps}
}
