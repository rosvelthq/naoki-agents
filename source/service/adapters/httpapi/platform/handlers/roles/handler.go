package roles

import (
	listorgroles "naokiagents/service/core/application/usecases/organizations/roles/list"
	listprojectroles "naokiagents/service/core/application/usecases/projects/roles/list"
)

type Handler struct {
	listOrgRoles *listorgroles.UseCase
	listPrjRoles *listprojectroles.UseCase
}

func NewHandler(
	listOrgRoles *listorgroles.UseCase,
	listPrjRoles *listprojectroles.UseCase,
) *Handler {
	return &Handler{
		listOrgRoles: listOrgRoles,
		listPrjRoles: listPrjRoles,
	}
}
