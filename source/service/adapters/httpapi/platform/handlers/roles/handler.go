package roles

import (
	listorganizationroles "naokiagents/service/core/application/usecases/organizations/resources/roles/list"
	listprojectroles "naokiagents/service/core/application/usecases/projects/resources/roles/list"
)

type Handler struct {
	listOrgRoles *listorganizationroles.UseCase
	listPrjRoles *listprojectroles.UseCase
}

func NewHandler(
	listOrgRoles *listorganizationroles.UseCase,
	listPrjRoles *listprojectroles.UseCase,
) *Handler {
	return &Handler{
		listOrgRoles: listOrgRoles,
		listPrjRoles: listPrjRoles,
	}
}
