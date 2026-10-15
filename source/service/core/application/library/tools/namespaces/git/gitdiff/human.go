package gitdiff

import (
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Ref   string   `json:"ref"`
		Paths []string `json:"paths"`
	}
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	if ref := core.TruncateHuman(strings.TrimSpace(a.Ref), core.MaxHumanLen); ref != "" {
		return Name + ": " + ref
	}
	if len(a.Paths) > 0 {
		return Name + ": selected paths"
	}
	return Name
}
