package jobreadiness

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/ticketblockers"
)

func (s *service) ForTicketOpenBlockers(ctx context.Context, ticketID string, opts interfaces.BlockerReadyOpts) (interfaces.WorkerReadyResult, error) {
	if ticketID == "" {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: "ticket_id is required", BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}

	open, err := ticketblockers.HasOpenBlockers(ctx, s.tickets, ticketID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if !open {
		return interfaces.WorkerReadyResult{Pass: true}, nil
	}

	res := interfaces.WorkerReadyResult{
		Pass:      false,
		Reason:    fmt.Sprintf("ticket %s has open BLOCKED_BY dependencies", ticketID),
		BlockKind: interfaces.WorkerBlockMinor,
	}
	if opts.PendingSnooze > 0 {
		res.SnoozeDuration = opts.PendingSnooze
	}
	return res, nil
}
