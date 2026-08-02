package lint

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase checks NAOKIFILE documents for parse errors, schema violations and
// soft heuristic warnings, and reports them as data rather than as an error.
//
// A document that fails to parse is a Finding, not a failed Execute: lint over
// five services must report all five, not stop at the first broken one. Execute
// returns a non-nil error only when the command itself is malformed.
type UseCase struct {
	parser output.NaokifileParser
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase returns a linter over parser.
func NewUseCase(parser output.NaokifileParser) *UseCase {
	if parser == nil {
		panic("lint naokifile: parser is required")
	}
	return &UseCase{parser: parser}
}
