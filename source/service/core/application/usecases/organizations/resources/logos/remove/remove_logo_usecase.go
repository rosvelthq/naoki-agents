package remove

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	objects    interfaces.ObjectStorageService
	pointer    output.OrganizationLogoPointer
	currentOrg input.CurrentOrganization
}

func NewUseCase(objects interfaces.ObjectStorageService, pointer output.OrganizationLogoPointer, currentOrg input.CurrentOrganization) *UseCase {
	return &UseCase{objects: objects, pointer: pointer, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
