package listtools

import (
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Server string `json:"server"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if a.Server != "" {
		return Name + " " + core.TruncateHuman(a.Server, core.MaxHumanLen)
	}
	return Name
}
