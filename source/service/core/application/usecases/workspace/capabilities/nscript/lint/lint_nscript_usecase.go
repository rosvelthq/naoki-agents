package lint

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase checks standalone NSCRIPT documents for parse errors, schema
// violations and unresolved placeholders, reporting them as data.
//
// Like the NAOKIFILE linter, a broken document is a Finding rather than a failed
// Execute, so a batch always reports on every input.
type UseCase struct {
	codec output.NaokifileScriptCodec
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase returns a script linter over codec.
func NewUseCase(codec output.NaokifileScriptCodec) *UseCase {
	if codec == nil {
		panic("lint nscript: script codec is required")
	}
	return &UseCase{codec: codec}
}
