package pressure

import "naokiagents/service/core/application/interfaces"

type Mode string

const (
	ModeAfterTurn     Mode = "after_turn"
	ModeNextIteration Mode = "next_iteration"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	TicketID  string
	Mode      Mode
}
