package reportblocked

import (
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Reason string `json:"reason"`
	}
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	if reason := core.TruncateHuman(a.Reason, core.MaxHumanLen); reason != "" {
		return Name + ": " + reason
	}
	return Name
}
