package testworkspace

import (
	"fmt"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Workspace string `json:"workspace"`
		Operation string `json:"operation"`
	}
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	if a.Operation != "" && a.Workspace != "" {
		return fmt.Sprintf("%s %s", core.TruncateHuman(a.Workspace, 40), a.Operation)
	}
	return Name
}
