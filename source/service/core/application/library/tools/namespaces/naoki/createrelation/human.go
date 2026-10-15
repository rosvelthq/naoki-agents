package createrelation

import (
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		FromTicketID string `json:"from_ticket_id"`
		ToTicketID   string `json:"to_ticket_id"`
		Type         string `json:"type"`
	}
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
		return Name
	}
	relType := strings.TrimSpace(strings.ToUpper(a.Type))
	from := core.TruncateHuman(a.FromTicketID, core.MaxHumanLen)
	to := core.TruncateHuman(a.ToTicketID, core.MaxHumanLen)
	if from != "" && to != "" && relType != "" {
		return fmt.Sprintf("%s %s→%s", relType, from, to)
	}
	return Name
}
