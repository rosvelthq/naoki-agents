package update

import (
	"context"
	"time"

	modelslibrary "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/library"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	platform := u.catalog.ActiveModels(time.Now().UTC())
	catalog, err := modelslibrary.BuildCatalog(ctx, cmd.OrganizationID, cmd.Policy.Normalize(), platform, u.credentials, u.providers)
	if err != nil {
		return Response{}, err
	}
	policy := cmd.Policy.Normalize()
	if len(policy.Models) == 0 {
		// An empty copy would mean "reset", which has its own call.
		return Response{}, llmmodelpolicy.ErrInvalid
	}
	custom := make([]string, 0)
	for _, model := range catalog.Models {
		if model.Provider == "custom" {
			custom = append(custom, model.Model)
		}
	}
	if err := policy.Validate(llmmodelpolicy.CatalogIDs(platform, custom)); err != nil {
		return Response{}, err
	}
	if err := policy.ValidateDefaultAvailability(catalog); err != nil {
		return Response{}, err
	}
	if err := u.repo.ReplacePolicy(ctx, cmd.OrganizationID, policy); err != nil {
		return Response{}, err
	}
	return Response{Catalog: catalog}, nil
}
