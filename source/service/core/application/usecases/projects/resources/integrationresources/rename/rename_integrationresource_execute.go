package rename

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/integration"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" || cmd.ResourceID == "" {
		return Response{}, errors.New("organization, project, and resource are required")
	}
	if !integration.ValidSlug(cmd.Slug) {
		return Response{}, errors.New("slug must be lower kebab-case")
	}
	resource, err := u.repository.GetIntegrationResourceByID(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.ResourceID)
	if err != nil {
		return Response{}, err
	}
	if resource == nil {
		return Response{}, errors.New("integration resource not found")
	}
	if resource.Slug == cmd.Slug {
		return Response{Slug: cmd.Slug}, nil
	}
	if err := u.repository.RenameResource(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.ResourceID, cmd.Slug, u.secretKey); err != nil {
		return Response{}, err
	}
	return Response{Slug: cmd.Slug}, nil
}
