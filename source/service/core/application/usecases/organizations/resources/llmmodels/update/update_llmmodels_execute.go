package update

import (
	"context"
	"time"

	"naokiagents/service/core/domain/llmmodelpolicy"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	platform := u.catalog.ActiveModels(time.Now().UTC())
	policy := cmd.Policy.Normalize()
	if len(policy.Models) == 0 {
		// An empty copy would mean "reset", which has its own call.
		return Response{}, llmmodelpolicy.ErrInvalid
	}
	if err := policy.Validate(llmmodelpolicy.CatalogIDs(platform)); err != nil {
		return Response{}, err
	}
	if err := u.repo.ReplacePolicy(ctx, cmd.OrganizationID, policy); err != nil {
		return Response{}, err
	}
	return Response{Catalog: llmmodelpolicy.BuildCatalog(policy, platform)}, nil
}
