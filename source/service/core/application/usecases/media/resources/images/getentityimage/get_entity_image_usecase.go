package getentityimage

import (
	"naokiagents/service/core/application/interfaces"
	getsignedurl "naokiagents/service/core/application/usecases/media/resources/images/getsignedurl"
	"naokiagents/service/core/ports/output"
)

// UseCase resolves an entity's current image pointer and returns a signed
// download URL for it, reusing the generic get-signed-url use case.
type UseCase struct {
	entities output.EntityImageRepository
	signed   *getsignedurl.UseCase
}

func NewUseCase(entities output.EntityImageRepository, signed *getsignedurl.UseCase) *UseCase {
	return &UseCase{entities: entities, signed: signed}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
