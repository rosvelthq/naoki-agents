package list

import (
	"context"
	"time"

	"naokiagents/service/core/domain/llmmodelpolicy"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	policy, err := u.repo.GetPolicy(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, err
	}
	custom, err := customModels(ctx, u.credentials, cmd.OrganizationID)
	if err != nil {
		return Response{}, err
	}
	return Response{Catalog: llmmodelpolicy.BuildCatalog(policy, u.catalog.ActiveModels(time.Now().UTC()), custom)}, nil
}
