package gitcommit

import (
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Message string `json:"message"`
	}
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	if msg := core.TruncateHuman(a.Message, core.MaxHumanLen); msg != "" {
		return Name + ": " + msg
	}
	return Name
}
