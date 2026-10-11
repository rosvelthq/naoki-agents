package generate

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase generates a structured product backlog from a name and description
// using a language model.
type UseCase struct {
	llm       output.LLMClient
	completer interfaces.MeteredCompleter
	model     string
}

func NewUseCase(llm output.LLMClient, completer interfaces.MeteredCompleter, model ...string) *UseCase {
	m := ""
	if len(model) > 0 {
		m = model[0]
	}
	return &UseCase{llm: llm, completer: completer, model: m}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
