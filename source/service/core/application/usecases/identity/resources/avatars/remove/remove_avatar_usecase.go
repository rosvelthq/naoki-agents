package remove

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	objects interfaces.ObjectStorageService
	pointer output.AccountAvatarPointer
}

func NewUseCase(objects interfaces.ObjectStorageService, pointer output.AccountAvatarPointer) *UseCase {
	if objects == nil {
		panic("remove_account_avatar: object storage service is required")
	}
	if pointer == nil {
		panic("remove_account_avatar: account avatar pointer is required")
	}

	return &UseCase{objects: objects, pointer: pointer}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
