package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
)

type UseCase struct {
	entitlements interfaces.EntitlementsService
	org          input.CurrentOrganization
}

func NewUseCase(entitlements interfaces.EntitlementsService, org input.CurrentOrganization) *UseCase {
	if entitlements == nil {
		panic("get: entitlements service is required")
	}
	if org == nil {
		panic("get: current organization is required")
	}
	return &UseCase{entitlements: entitlements, org: org}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
