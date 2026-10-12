package organizations

import (
	createorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
	getsettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/get"
	updatesettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/update"
	"naokiagents/service/core/ports/output"
)

type Handler struct {
	createOrg             *createorganization.UseCase
	orgs                  output.OrganizationRepository
	getRuntimeSettings    *getsettings.UseCase
	updateRuntimeSettings *updatesettings.UseCase
}

func (h *Handler) WithRuntimeSettings(get *getsettings.UseCase, update *updatesettings.UseCase) *Handler {
	h.getRuntimeSettings = get
	h.updateRuntimeSettings = update
	return h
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
