package jobreadiness

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/repoimagebuild"
)

func (s *service) ForTicketImageBuilds(ctx context.Context, ticketID string, opts interfaces.ImageBuildReadyOpts) (interfaces.WorkerReadyResult, error) {
	if ticketID == "" {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: "ticket_id is required", BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}

	tk, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if tk == nil {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: fmt.Sprintf("ticket %s not found", ticketID), BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}

	tracker, err := s.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if tracker == nil {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: fmt.Sprintf("tracker %s not found", tk.TicketTrackerID), BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}

	rows, err := s.links.ListByProjectWithRepo(ctx, tracker.ProjectID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if len(rows) == 0 {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: "project has no linked repositories", BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}

	for _, row := range rows {
		build, err := s.imageBuilds.GetLatest(ctx, row.Repository.ID)
		if err != nil {
			return interfaces.WorkerReadyResult{}, err
		}
		if build == nil || build.Status != repoimagebuild.StatusSucceeded || build.Digest == "" {
			res := interfaces.WorkerReadyResult{
				Pass:      false,
				Reason:    fmt.Sprintf("no succeeded image build for repo %s", row.Repository.FullName),
				BlockKind: interfaces.WorkerBlockMinor,
			}
			if opts.PendingSnooze > 0 {
				res.SnoozeDuration = opts.PendingSnooze
			}
			return res, nil
		}
		if !repoimagebuild.SmokeSatisfiesReadiness(build.SmokeStatus, build.SmokeSkipReason) {
			res := interfaces.WorkerReadyResult{
				Pass:      false,
				Reason:    fmt.Sprintf("image smoke not ready for repo %s (smoke=%s)", row.Repository.FullName, build.SmokeStatus),
				BlockKind: interfaces.WorkerBlockMinor,
			}
			if opts.PendingSnooze > 0 {
				res.SnoozeDuration = opts.PendingSnooze
			}
			return res, nil
		}
	}

	return interfaces.WorkerReadyResult{Pass: true}, nil
}
