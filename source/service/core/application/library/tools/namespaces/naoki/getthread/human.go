package getthread

import (
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		ThreadID string `json:"thread_id"`
	}
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	if id := core.TruncateHuman(a.ThreadID, core.MaxHumanLen); id != "" {
		return id
	}
	return Name
}
