package askclarification

import (
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Question string `json:"question"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if question := core.TruncateHuman(a.Question, core.MaxHumanLen); question != "" {
		return Name + ": " + question
	}
	return Name
}
