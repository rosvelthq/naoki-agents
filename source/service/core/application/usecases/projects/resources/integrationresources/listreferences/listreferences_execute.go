package listreferences

import (
	"context"
	"errors"
	"naokiagents/service/core/application/library/integrationrefs"
	"naokiagents/service/core/domain/integration"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" {
		return Response{}, errors.New("organization_id and project_id are required")
	}
	resources, err := u.resources.ListIntegrationResources(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, err
	}
	var items []Item
	for _, resource := range resources {
		if !resource.Enabled {
			continue
		}
		for _, descriptor := range integrationrefs.Descriptors(resource.Provider) {
			canonical, _ := integration.CanonicalName(resource.Slug, descriptor.Key)
			status := "not_requested"
			if cmd.TicketID != "" {
				assignment, err := u.repository.GetTicketAssignment(ctx, cmd.OrganizationID, resource.ID, cmd.TicketID)
				if err != nil {
					return Response{}, err
				}
				if assignment != nil {
					status = assignment.Status
				}
			}
			scope := ""
			if descriptor.RequiresTicket {
				scope = "ticket"
			}
			items = append(items, Item{ResourceID: resource.ID, ResourceSlug: resource.Slug, Provider: string(resource.Provider), OutputKey: descriptor.Key, Sugar: "int." + resource.Slug + "." + descriptor.Key, Canonical: canonical, Label: descriptor.Label, Sensitive: descriptor.Sensitive, RequiresScope: scope, AssignmentStatus: status})
		}
	}
	return Response{References: items}, nil
}
