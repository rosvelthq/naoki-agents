package webfetch

import (
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		URL string `json:"url"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if url := core.TruncateHuman(a.URL, core.MaxHumanLen); url != "" {
		return url
	}
	return Name
}
