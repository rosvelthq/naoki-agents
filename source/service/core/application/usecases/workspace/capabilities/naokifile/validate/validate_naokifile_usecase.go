package validate

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct{ parser output.NaokifileParser }

func NewUseCase(parser output.NaokifileParser) *UseCase {
	if parser == nil {
		panic("validate naokifile: parser is required")
	}
	return &UseCase{parser}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
