package gitdiff

import (
	"strings"

	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Ref string `json:"ref"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	if ref := core.TruncateHuman(strings.TrimSpace(a.Ref), core.MaxHumanLen); ref != "" {
		return Name + ": " + ref
	}
	return Name
}
