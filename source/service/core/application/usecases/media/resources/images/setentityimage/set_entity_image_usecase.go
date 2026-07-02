package setentityimage

import (
	"naokiagents/service/core/application/interfaces"
	deleteimage "naokiagents/service/core/application/usecases/media/resources/images/delete"
	"naokiagents/service/core/application/usecases/media/resources/images/upload"
	"naokiagents/service/core/ports/output"
)

// UseCase sets the single current image of an entity (avatar, org logo,
// agent image): it uploads the new binary, repoints the entity at it, and
// deletes the image it replaced. It composes the generic upload and
// delete use cases rather than re-implementing blob orchestration.
type UseCase struct {
	upload   *upload.UseCase
	entities output.EntityImageRepository
	remove   *deleteimage.UseCase
}

func NewUseCase(up *upload.UseCase, entities output.EntityImageRepository, remove *deleteimage.UseCase) *UseCase {
	return &UseCase{upload: up, entities: entities, remove: remove}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
