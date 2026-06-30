package organizations

import (
	createorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
	"naokiagents/service/core/ports/output"
)

type Handler struct {
	createOrg *createorganization.UseCase
	orgs      output.OrganizationRepository
}

func NewHandler(
	createOrg *createorganization.UseCase,
	orgs output.OrganizationRepository,
) *Handler {
	return &Handler{
		createOrg: createOrg,
		orgs:      orgs,
	}
}
