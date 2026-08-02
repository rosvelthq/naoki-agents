package plan

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase resolves a group of NAOKIFILEs into the wiring their environments
// would receive: service slugs, port bindings, public routes, peer URLs and
// NKI vars.
//
// It is the dry-run half of boot/`up` — same inputs, same resolution, no side
// effects — so the two cannot drift.
type UseCase struct {
	parser output.NaokifileParser
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase returns a planner over parser.
func NewUseCase(parser output.NaokifileParser) *UseCase {
	if parser == nil {
		panic("plan environments: parser is required")
	}
	return &UseCase{parser: parser}
}
