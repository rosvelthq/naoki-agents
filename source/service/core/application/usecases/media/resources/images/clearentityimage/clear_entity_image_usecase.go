package clearentityimage

import (
	"naokiagents/service/core/application/interfaces"
	deleteimage "naokiagents/service/core/application/usecases/media/resources/images/delete"
	"naokiagents/service/core/ports/output"
)

// UseCase clears an entity's image pointer and deletes the image it
// referenced. Idempotent: clearing an entity with no image is a no-op.
type UseCase struct {
	entities output.EntityImageRepository
	remove   *deleteimage.UseCase
}

func NewUseCase(entities output.EntityImageRepository, remove *deleteimage.UseCase) *UseCase {
	return &UseCase{entities: entities, remove: remove}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
