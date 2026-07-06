package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs       output.OrganizationRepository
	accounts   output.AccountRepository
	avatars    output.AccountAvatarPointer
	images     interfaces.ObjectStorageService
	currentOrg input.CurrentOrganization
}

// NewUseCase builds the list-members use case. avatars and images are optional:
// when object storage is disabled they may be nil and member avatar URLs are
// simply omitted (D-27).
func NewUseCase(orgs output.OrganizationRepository, accounts output.AccountRepository, avatars output.AccountAvatarPointer, images interfaces.ObjectStorageService, currentOrg input.CurrentOrganization) *UseCase {
	return &UseCase{orgs: orgs, accounts: accounts, avatars: avatars, images: images, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
