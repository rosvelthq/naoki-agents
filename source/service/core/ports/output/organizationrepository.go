package output

import (
	"context"

	"naokiagents/service/core/domain/organization"
)

type OrganizationRepository interface {
	Create(ctx context.Context, org organization.Organization) (string, error)
	GetByID(ctx context.Context, id string) (*organization.Organization, error)
	Update(ctx context.Context, org organization.Organization) error
	Delete(ctx context.Context, id string) error
	HasActiveProjects(ctx context.Context, id string) (bool, error)
	AddMember(ctx context.Context, accountID, organizationID string) error
	IsMember(ctx context.Context, accountID, organizationID string) (bool, error)
	ListMembers(ctx context.Context, organizationID string) ([]organization.Member, error)
	GetMember(ctx context.Context, organizationID, accountID string) (*organization.Member, error)
	UpdateMember(ctx context.Context, member organization.Member) error
	RemoveMember(ctx context.Context, organizationID, accountID string) error
	CountOwners(ctx context.Context, organizationID string) (int, error)
	ListByAccount(ctx context.Context, accountID string) ([]organization.OrganizationWithMembership, error)
	// GetOrganizationIDByToken resolves the organization for auth-only invite flows (token is globally unique).
	GetOrganizationIDByToken(ctx context.Context, token string) (string, error)
	CountActiveMembers(ctx context.Context, organizationID string) (int64, error)
}
