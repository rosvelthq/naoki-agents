package upload

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	objects    interfaces.ObjectStorageService
	buckets    output.BucketRepository
	tickets    output.TicketRepository
	currentOrg input.CurrentOrganization
}

func NewUseCase(
	objects interfaces.ObjectStorageService,
	buckets output.BucketRepository,
	tickets output.TicketRepository,
	currentOrg input.CurrentOrganization,
) *UseCase {
	if objects == nil {
		panic("upload_attachment: object storage service is required")
	}
	if buckets == nil {
		panic("upload_attachment: bucket repository is required")
	}
	if tickets == nil {
		panic("upload_attachment: ticket repository is required")
	}
	if currentOrg == nil {
		panic("upload_attachment: current organization is required")
	}
	return &UseCase{objects: objects, buckets: buckets, tickets: tickets, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
