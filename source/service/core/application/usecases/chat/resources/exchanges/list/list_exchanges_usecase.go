package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	reader output.LLMExchangeReader
}

func NewUseCase(reader output.LLMExchangeReader) *UseCase {
	if reader == nil {
		panic("list LLM exchanges: LLM exchange reader is required")
	}
	return &UseCase{reader: reader}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
