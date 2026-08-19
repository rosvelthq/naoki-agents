package orgagents

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

// ResolveAssignmentID maps the canonical seed FullstackAgentID to this org's
// provisioned Naoki Fullstack agent. Clients may pass either the org-scoped UUID
// or the stable catalog UUID from seeds/docs.
func ResolveAssignmentID(ctx context.Context, orgAgents output.OrgAgentRepository, requested string) (string, error) {
	if requested == "" || requested != agent.FullstackAgentID {
		return requested, nil
	}
	agents, err := orgAgents.ListByOrganization(ctx)
	if err != nil {
		return "", fmt.Errorf("list org agents: %w", err)
	}
	for _, ag := range agents {
		if ag.Name == agent.FullstackAgentName && ag.Status == organization.AgentStatusActive {
			return ag.ID, nil
		}
	}
	return "", fmt.Errorf("%w: %s", organization.ErrAgentNotFound, agent.FullstackAgentID)
}
