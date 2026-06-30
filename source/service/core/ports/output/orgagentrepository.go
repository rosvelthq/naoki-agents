package output

import (
	"context"

	"naokiagents/service/core/domain/organization"
)

type OrgAgentRepository interface {
	Create(ctx context.Context, agent organization.Agent) (string, error)
	GetByID(ctx context.Context, id string) (*organization.Agent, error)
	ListByOrganization(ctx context.Context) ([]organization.Agent, error)
	Update(ctx context.Context, agent organization.Agent) error
	Delete(ctx context.Context, id string) error
	LinkSkill(ctx context.Context, agentID, skillID string) error
	UnlinkSkill(ctx context.Context, agentID, skillID string) error
	ListSkillIDs(ctx context.Context, agentID string) ([]string, error)
}
