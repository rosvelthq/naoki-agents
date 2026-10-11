package done

import (
	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/core"
)

func (*Tool) ToHumanString(call llm.ToolCall) string {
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
