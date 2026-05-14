package output

import (
	"context"

	"naokiagents/service/core/domain/project"
)

type ProjectMemberRepository interface {
	Add(ctx context.Context, member project.Member) error
	Remove(ctx context.Context, projectID, accountID string) error
	// RemoveByOrganization removes the account from all projects in the organization.
	RemoveByOrganization(ctx context.Context, organizationID, accountID string) error
	List(ctx context.Context, projectID string) ([]project.Member, error)
	Update(ctx context.Context, member project.Member) error
	Get(ctx context.Context, projectID, accountID string) (*project.Member, error)
}
