package setlogo

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	objects    interfaces.ObjectStorageService
	buckets    output.BucketRepository
	pointer    output.OrganizationLogoPointer
	currentOrg input.CurrentOrganization
}

func NewUseCase(
	objects interfaces.ObjectStorageService,
	buckets output.BucketRepository,
	pointer output.OrganizationLogoPointer,
	currentOrg input.CurrentOrganization,
) *UseCase {
	if objects == nil {
		panic("set_logo: object storage service is required")
	}
	if buckets == nil {
		panic("set_logo: bucket repository is required")
	}
	if pointer == nil {
		panic("set_logo: organization logo pointer is required")
	}
	if currentOrg == nil {
		panic("set_logo: current organization is required")
	}

	return &UseCase{objects: objects, buckets: buckets, pointer: pointer, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
