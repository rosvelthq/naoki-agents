package websearch

import (
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Query string `json:"query"`
	}
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	if query := core.TruncateHuman(a.Query, core.MaxHumanLen); query != "" {
		return query
	}
	return Name
}
