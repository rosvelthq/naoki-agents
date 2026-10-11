package validateworkspace

import (
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime/tools/core"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Workspace string `json:"workspace"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if ws := core.TruncateHuman(a.Workspace, core.MaxHumanLen); ws != "" {
		return ws
	}
	return Name
}
