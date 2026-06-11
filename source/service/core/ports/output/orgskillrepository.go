package output

import (
	"context"

	"naokiagents/service/core/domain/organization"
)

type OrgSkillRepository interface {
	Create(ctx context.Context, skill organization.Skill) (string, error)
	GetByID(ctx context.Context, organizationID, id string) (*organization.Skill, error)
	ListByOrganization(ctx context.Context, organizationID string) ([]organization.Skill, error)
	Update(ctx context.Context, skill organization.Skill) error
	Delete(ctx context.Context, organizationID, id string) error
}
