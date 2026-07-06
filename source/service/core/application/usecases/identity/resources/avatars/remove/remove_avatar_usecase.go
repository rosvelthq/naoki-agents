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
	return &UseCase{objects: objects, pointer: pointer}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
