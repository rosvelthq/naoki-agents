package list

import (
	"context"
	"time"

	modelslibrary "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/library"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	policy, err := u.repo.GetPolicy(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, err
	}
	catalog, err := modelslibrary.BuildCatalog(ctx, cmd.OrganizationID, policy, u.catalog.ActiveModels(time.Now().UTC()), u.credentials, u.providers)
	if err != nil {
		return Response{}, err
	}
	return Response{Catalog: catalog}, nil
}
