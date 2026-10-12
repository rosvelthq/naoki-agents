package reset

import (
	"context"
	"time"

	"naokiagents/service/core/domain/llmmodelpolicy"
)

// Execute drops the organization copy; the whole platform catalog applies again.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := u.repo.ReplacePolicy(ctx, cmd.OrganizationID, llmmodelpolicy.Policy{}); err != nil {
		return Response{}, err
	}
	custom, err := customModels(ctx, u.credentials, cmd.OrganizationID)
	if err != nil {
		return Response{}, err
	}
	return Response{Catalog: llmmodelpolicy.BuildCatalog(llmmodelpolicy.Policy{}, u.catalog.ActiveModels(time.Now().UTC()), custom)}, nil
}
