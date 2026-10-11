package giveup

import (
	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/core"
)

func (*Tool) ToHumanString(call llm.ToolCall) string {
	var a struct {
		Reason string `json:"reason"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if reason := core.TruncateHuman(a.Reason, core.MaxHumanLen); reason != "" {
		return Name + ": " + reason
	}
	return Name
}
