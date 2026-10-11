package run

import (
	"runtime"

	"naokiagents/platform/llm"
)

func (*Tool) ToHumanString(_ llm.ToolCall) string {
	if runtime.GOOS == "windows" {
		return "cmd"
	}
	return "sh"
}
