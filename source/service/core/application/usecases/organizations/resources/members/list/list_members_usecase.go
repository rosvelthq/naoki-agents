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

// NewUseCase builds the list-members use case. All ports are required: when
// object storage is disabled the caller injects a noop image service and member
// avatar URLs are simply omitted (D-27) rather than passing nil.
func NewUseCase(orgs output.OrganizationRepository, accounts output.AccountRepository, avatars output.AccountAvatarPointer, images interfaces.ObjectStorageService, currentOrg input.CurrentOrganization) *UseCase {
	if orgs == nil {
		panic("list_members: organization repository is required")
	}
	if accounts == nil {
		panic("list_members: account repository is required")
	}
	if avatars == nil {
		panic("list_members: account avatar pointer is required")
	}
	if images == nil {
		panic("list_members: object storage service is required (use a noop when disabled)")
	}
	if currentOrg == nil {
		panic("list_members: current organization is required")
	}
	return &UseCase{orgs: orgs, accounts: accounts, avatars: avatars, images: images, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
