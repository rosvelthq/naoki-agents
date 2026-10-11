package calltool

import (
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime/tools/core"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Server string `json:"server"`
		Tool   string `json:"tool"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if a.Server != "" && a.Tool != "" {
		return core.TruncateHuman(a.Server+"/"+a.Tool, core.MaxHumanLen)
	}
	return Name
}
