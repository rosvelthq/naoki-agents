package writefile

import (
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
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
