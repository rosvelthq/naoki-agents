package run

import (
	"runtime"

	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(_ output.LLMToolCall) string {
	if runtime.GOOS == "windows" {
		return "cmd"
	}
	return "sh"
}
