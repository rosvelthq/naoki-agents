package upsert

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/library/integrationrefs"
	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/variable"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if !variable.ValidName(cmd.Name) {
		return Response{}, fmt.Errorf("invalid variable name: %q", cmd.Name)
	}
	if cmd.Value == "" {
		return Response{}, fmt.Errorf("value is required")
	}
	parsed, err := integrationrefs.ParseTemplate(cmd.Value)
	if err != nil {
		return Response{}, err
	}
	if len(parsed) > 0 && (u.resources == nil || cmd.OrganizationID == "") {
		return Response{}, fmt.Errorf("integration references are not configured")
	}
	target, err := variable.ParseValueTarget(cmd.ValueTarget)
	if err != nil {
		return Response{}, err
	}

	p, err := u.projects.GetByID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("%w: %s", project.ErrNotFound, cmd.ProjectID)
	}
	ok, err := u.links.ExistsByProjectAndRepository(ctx, p.ID, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("check repository link: %w", err)
	}
	if !ok {
		return Response{}, fmt.Errorf("%w: repository %s project %s", variable.ErrRepositoryNotLinked, cmd.RepositoryID, p.ID)
	}

	sensitive := cmd.Sensitive
	sourceKind := variable.SourceKindLiteral
	references := make([]integration.Reference, 0, len(parsed))
	if len(parsed) > 0 {
		sourceKind = variable.SourceKindIntegrationTemplate
		for _, parsedRef := range parsed {
			resource, err := u.resources.GetIntegrationResourceBySlug(ctx, cmd.OrganizationID, p.ID, parsedRef.Slug)
			if err != nil {
				return Response{}, fmt.Errorf("get integration resource %s: %w", parsedRef.Slug, err)
			}
			if resource == nil || !resource.Enabled {
				return Response{}, fmt.Errorf("integration resource %q is unavailable", parsedRef.Slug)
			}
			descriptor, ok := integrationrefs.Descriptor(resource.Provider, parsedRef.OutputKey)
			if !ok {
				return Response{}, fmt.Errorf("integration %q does not expose output %q", parsedRef.Slug, parsedRef.OutputKey)
			}
			sensitive = sensitive || descriptor.Sensitive
			references = append(references, integration.Reference{
				Ordinal: parsedRef.Ordinal, ResourceID: resource.ID, ResourceSlug: resource.Slug,
				Provider: resource.Provider, OutputKey: parsedRef.OutputKey, Sensitive: descriptor.Sensitive,
			})
		}
	} else if sensitive {
		sourceKind = variable.SourceKindVaultSecret
	}
	v := variable.Variable{
		ProjectID:             p.ID,
		RepositoryID:          cmd.RepositoryID,
		Name:                  cmd.Name,
		ValueTarget:           target,
		Sensitive:             sensitive,
		SourceKind:            sourceKind,
		Value:                 cmd.Value,
		IntegrationReferences: references,
	}
	if err := u.vars.Upsert(ctx, v, []variable.ValueTarget{target}); err != nil {
		return Response{}, fmt.Errorf("upsert variable: %w", err)
	}

	resp := Response{
		Name:        cmd.Name,
		Sensitive:   sensitive,
		ValueTarget: string(target),
	}
	if !sensitive {
		resp.Value = cmd.Value
	}
	return resp, nil
}
