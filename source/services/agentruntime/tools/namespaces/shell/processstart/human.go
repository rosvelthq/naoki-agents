package processstart

import "naokiagents/platform/llm"

func (*Tool) ToHumanString(_ llm.ToolCall) string {
	return "Start background process"
}
