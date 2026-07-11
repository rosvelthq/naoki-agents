package processstart

import "naokiagents/service/core/ports/output"

func (*Tool) ToHumanString(_ output.LLMToolCall) string {
	return "Start background process"
}
