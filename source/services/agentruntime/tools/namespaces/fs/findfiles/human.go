package findfiles

import (
	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/core"
)

func (*Tool) ToHumanString(call llm.ToolCall) string {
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
