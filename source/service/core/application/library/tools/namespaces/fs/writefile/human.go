package writefile

import (
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a runArgs
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	if base := core.PathBasename(a.Path); base != "" {
		return Name + ": " + base
	}
	return Name
}
