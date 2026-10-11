package gitdiff

import (
	"strings"

	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/core"
)

func (*Tool) ToHumanString(call llm.ToolCall) string {
	var a struct {
		Ref string `json:"ref"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if ref := core.TruncateHuman(strings.TrimSpace(a.Ref), core.MaxHumanLen); ref != "" {
		return Name + ": " + ref
	}
	return Name
}
