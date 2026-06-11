package library

import (
	"time"

	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/organization"
)

func DefaultAgent(orgID string, now time.Time) organization.Agent {
	return organization.Agent{
		OrganizationID: orgID,
		Name:           agent.FullstackAgentName,
		Description:    "Default fullstack coding agent",
		Status:         organization.AgentStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}
