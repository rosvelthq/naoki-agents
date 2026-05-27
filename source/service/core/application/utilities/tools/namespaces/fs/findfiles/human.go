package findfiles

import (
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Pattern string `json:"pattern"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if pattern := core.TruncateHuman(a.Pattern, core.MaxHumanLen); pattern != "" {
		return Name + ": " + pattern
	}
	return Name
}
