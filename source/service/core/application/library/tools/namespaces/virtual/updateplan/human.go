package updateplan

import (
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a planArgs
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	if len(a.Plan) == 0 {
		return Name
	}
	done := 0
	current := ""
	for _, s := range a.Plan {
		switch s.Status {
		case StatusCompleted:
			done++
		case StatusInProgress:
			if current == "" {
				current = strings.TrimSpace(s.Step)
			}
		}
	}
	if current != "" {
		return fmt.Sprintf("%d/%d · %s", done, len(a.Plan), core.TruncateHuman(current, core.MaxHumanLen))
	}
	return fmt.Sprintf("%d/%d steps", done, len(a.Plan))
}
