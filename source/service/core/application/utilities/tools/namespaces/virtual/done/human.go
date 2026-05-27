package done

import (
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Summary string `json:"summary"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if summary := core.TruncateHuman(a.Summary, core.MaxHumanLen); summary != "" {
		return Name + ": " + summary
	}
	return Name
}
