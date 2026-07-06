package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs       output.OrganizationRepository
	logo       output.OrganizationLogoPointer
	images     interfaces.ObjectStorageService
	currentOrg input.CurrentOrganization
}

// NewUseCase builds the get-organization use case. logo and images are optional:
// when object storage is disabled they may be nil and the logo URL is omitted
// (D-27).
func NewUseCase(orgs output.OrganizationRepository, logo output.OrganizationLogoPointer, images interfaces.ObjectStorageService, currentOrg input.CurrentOrganization) *UseCase {
	return &UseCase{orgs: orgs, logo: logo, images: images, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
