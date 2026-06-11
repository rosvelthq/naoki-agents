package organizationprovision

import (
	"context"
	"fmt"
	"time"

	provlibrary "naokiagents/service/core/application/services/organizationprovision/library"
	"naokiagents/service/core/ports/output"
)

func (s *service) OnOrganizationCreated(ctx context.Context, orgID, ownerAccountID string) error {
	for _, h := range s.hooks {
		if err := h.run(ctx, orgID, ownerAccountID); err != nil {
			return fmt.Errorf("org provision hook %q: %w", h.name, err)
		}
	}
	return nil
}

func (s *service) seedDefaultCatalog(
	agents output.OrgAgentRepository,
) func(ctx context.Context, orgID, _ string) error {
	return func(ctx context.Context, orgID, _ string) error {
		now := time.Now()
		if _, err := agents.Create(ctx, provlibrary.DefaultAgent(orgID, now)); err != nil {
			return fmt.Errorf("create default agent: %w", err)
		}
		return nil
	}
}
