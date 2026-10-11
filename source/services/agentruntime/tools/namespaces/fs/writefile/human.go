package writefile

import (
	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/core"
)

func (*Tool) ToHumanString(call llm.ToolCall) string {
	var a struct {
		Path string `json:"path"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if base := core.PathBasename(a.Path); base != "" {
		return Name + ": " + base
	}
	return Name
}
