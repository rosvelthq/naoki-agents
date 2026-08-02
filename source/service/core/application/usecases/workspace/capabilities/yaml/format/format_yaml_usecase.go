package format

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase renders NAOKIFILE and NSCRIPT documents in canonical YAML form.
//
// Unlike the linters, a document that fails to parse *is* a failed Execute here:
// there is no meaningful normalized form of a broken document, and silently
// echoing the input back would let --write claim success on a file it never
// formatted.
type UseCase struct {
	parser output.NaokifileParser
	codec  output.NaokifileScriptCodec
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase returns a formatter over parser (NAOKIFILE) and codec (NSCRIPT).
func NewUseCase(parser output.NaokifileParser, codec output.NaokifileScriptCodec) *UseCase {
	if parser == nil {
		panic("format yaml: parser is required")
	}
	if codec == nil {
		panic("format yaml: script codec is required")
	}
	return &UseCase{parser: parser, codec: codec}
}
