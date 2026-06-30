package output

import (
	"context"

	"naokiagents/service/core/domain/organization"
)

type OrgSkillRepository interface {
	Create(ctx context.Context, skill organization.Skill) (string, error)
	GetByID(ctx context.Context, id string) (*organization.Skill, error)
	ListByOrganization(ctx context.Context) ([]organization.Skill, error)
	Update(ctx context.Context, skill organization.Skill) error
	Delete(ctx context.Context, id string) error
}
