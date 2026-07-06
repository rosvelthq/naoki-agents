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
	if objects == nil {
		panic("set_account_avatar: object storage service is required")
	}
	if buckets == nil {
		panic("set_account_avatar: bucket repository is required")
	}
	if pointer == nil {
		panic("set_account_avatar: account avatar pointer is required")
	}

	return &UseCase{objects: objects, buckets: buckets, pointer: pointer}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
