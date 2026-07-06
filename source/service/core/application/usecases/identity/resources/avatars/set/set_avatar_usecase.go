package set

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase sets the acting account's avatar: validate → store object in the
// platform public bucket → repoint idn_accounts.avatar_object_id → drop the old
// object.
type UseCase struct {
	objects interfaces.ObjectStorageService
	buckets output.BucketRepository
	pointer output.AccountAvatarPointer
}

func NewUseCase(
	objects interfaces.ObjectStorageService,
	buckets output.BucketRepository,
	pointer output.AccountAvatarPointer,
) *UseCase {
	return &UseCase{objects: objects, buckets: buckets, pointer: pointer}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
