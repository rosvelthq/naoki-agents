package reportproblem

import (
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime/tools/core"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Description string `json:"description"`
		Severity    string `json:"severity"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	desc := core.TruncateHuman(a.Description, core.MaxHumanLen)
	severity := strings.TrimSpace(a.Severity)
	switch {
	case desc != "" && severity != "":
		return fmt.Sprintf("%s (%s)", desc, severity)
	case desc != "":
		return desc
	default:
		return Name
	}
}
