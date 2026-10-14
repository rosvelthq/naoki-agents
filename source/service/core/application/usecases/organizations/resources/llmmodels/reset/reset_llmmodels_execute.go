package reset

import (
	"context"
	"time"

	modelslibrary "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/library"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

// Execute drops the organization copy; the whole platform catalog applies again.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := u.repo.ReplacePolicy(ctx, cmd.OrganizationID, llmmodelpolicy.Policy{}); err != nil {
		return Response{}, err
	}
	catalog, err := modelslibrary.BuildCatalog(ctx, cmd.OrganizationID, llmmodelpolicy.Policy{}, u.catalog.ActiveModels(time.Now().UTC()), u.credentials, u.providers)
	if err != nil {
		return Response{}, err
	}
	return Response{Catalog: catalog}, nil
}
