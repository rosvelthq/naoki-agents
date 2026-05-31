package decorators

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/jobpayload"
	"naokiagents/service/core/domain/job"
)

// TicketJobBroadcastHandler decorates a worker handler to emit ticket job
// broadcasts at the start of Handle.
type TicketJobBroadcastHandler struct {
	inner     interfaces.WorkerHandler
	broadcast interfaces.BroadcastService
}

var _ interfaces.WorkerHandler = (*TicketJobBroadcastHandler)(nil)

func WithTicketJobBroadcast(inner interfaces.WorkerHandler, broadcast interfaces.BroadcastService) interfaces.WorkerHandler {
	return &TicketJobBroadcastHandler{
		inner:     inner,
		broadcast: broadcast,
	}
}

func (d *TicketJobBroadcastHandler) Kind() job.Kind { return d.inner.Kind() }

func (d *TicketJobBroadcastHandler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	rr, err := d.inner.IsHandleable(ctx, j)

	var ids []string
	if v, parseErr := jobpayload.TicketIDsFromRaw(j.Payload); parseErr == nil {
		ids = v
	}

	// Broadcast terminal readiness decisions:
	// - Critical block -> UNWORKABLE (terminal, no retry)
	// - Error -> FAILED (pool will mark terminal Failed)
	// Minor snoozes are not terminal; do not broadcast finished.
	if d.broadcast != nil && len(ids) > 0 {
		if err != nil {
			_ = d.broadcast.Publish(ctx, broadcastutil.TicketJobFinished{
				TicketIDs: ids, JobID: j.ID, JobKind: string(j.Kind), Result: string(job.LogStatusFailed),
			})
		} else if !rr.Pass && rr.BlockKind == interfaces.WorkerBlockCritical {
			_ = d.broadcast.Publish(ctx, broadcastutil.TicketJobFinished{
				TicketIDs: ids, JobID: j.ID, JobKind: string(j.Kind), Result: string(job.LogStatusUnworkable),
			})
		}
	}

	return rr, err
}

func (d *TicketJobBroadcastHandler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	var ids []string
	if v, err := jobpayload.TicketIDsFromRaw(j.Payload); err == nil {
		ids = v
	}

	if d.broadcast != nil && len(ids) > 0 {
		_ = d.broadcast.Publish(ctx, broadcastutil.TicketJobClaimed{
			TicketIDs: ids, JobID: j.ID, JobKind: string(j.Kind),
		})
	}

	res, err := d.inner.Handle(ctx, j)
	if err != nil {
		if d.broadcast != nil && len(ids) > 0 {
			_ = d.broadcast.Publish(ctx, broadcastutil.TicketJobFinished{
				TicketIDs: ids, JobID: j.ID, JobKind: string(j.Kind), Result: string(job.LogStatusFailed),
			})
		}
		return interfaces.WorkerHandlerResult{}, err
	}

	if d.broadcast != nil && len(ids) > 0 {
		_ = d.broadcast.Publish(ctx, broadcastutil.TicketJobFinished{
			TicketIDs: ids, JobID: j.ID, JobKind: string(j.Kind), Result: string(res.Status),
		})
	}

	return res, nil
}
