package listtools

import (
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Server string   `json:"server"`
		Names  []string `json:"names"`
	}
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	if a.Server != "" {
		out := Name + " " + core.TruncateHuman(a.Server, core.MaxHumanLen)
		if len(a.Names) > 0 {
			out += " selected tools"
		}
		return out
	}
	return Name
}
