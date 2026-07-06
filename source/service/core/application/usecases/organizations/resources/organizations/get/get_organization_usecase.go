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

// NewUseCase builds the get-organization use case. All ports are required: when
// object storage is disabled the caller injects a noop image service and the
// logo URL is simply omitted (D-27) rather than passing nil.
func NewUseCase(orgs output.OrganizationRepository, logo output.OrganizationLogoPointer, images interfaces.ObjectStorageService, currentOrg input.CurrentOrganization) *UseCase {
	if orgs == nil {
		panic("get_organization: organization repository is required")
	}
	if logo == nil {
		panic("get_organization: organization logo pointer is required")
	}
	if images == nil {
		panic("get_organization: object storage service is required (use a noop when disabled)")
	}
	if currentOrg == nil {
		panic("get_organization: current organization is required")
	}
	return &UseCase{orgs: orgs, logo: logo, images: images, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
