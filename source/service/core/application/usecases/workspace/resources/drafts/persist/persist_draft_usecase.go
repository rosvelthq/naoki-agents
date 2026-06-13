package persist

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase persists canonical NAOKIFILE bytes into virtual_naokifiles.
type UseCase struct {
	virtuals output.NaokifileRepository
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// New requires a non-nil virtuals repository pointer.
func New(virtuals output.NaokifileRepository) *UseCase {
	return &UseCase{virtuals: virtuals}
}
