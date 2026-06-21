package jobdispatch

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
)

// Enqueue persists each request in order; a failure on request N does not
// roll back jobs 1..N-1 already written to the queue.
func (s *service) Enqueue(ctx context.Context, requests ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	if s.queue == nil {
		return nil, fmt.Errorf("job dispatch: queue unavailable")
	}
	if len(requests) == 0 {
		return nil, fmt.Errorf("job dispatch: no requests")
	}

	out := make([]job.Job, 0, len(requests))
	for _, req := range requests {
		if req == nil {
			return nil, fmt.Errorf("job dispatch: nil request")
		}
		payload, err := req.PayloadBytes()
		if err != nil {
			return nil, fmt.Errorf("job dispatch: marshal %T payload: %w", req, err)
		}
		idem := strings.TrimSpace(req.IdempotencyKey())
		if idem == "" {
			return nil, fmt.Errorf("job dispatch: empty idempotency key for %T", req)
		}
		j, err := job.New(req.Kind(), payload, idem)
		if err != nil {
			return nil, fmt.Errorf("job dispatch: construct %s job: %w", req.Kind(), err)
		}
		if lk, ok := req.(interfaces.JobEnqueueLockKey); ok {
			if key := strings.TrimSpace(lk.LockKey()); key != "" {
				j.LockKey = key
			}
		}
		if p, ok := req.(interfaces.JobEnqueuePriority); ok {
			j.Priority = p.JobPriority()
		}
		if n := req.MaxAttempts(); n > 0 {
			j.MaxAttempts = n
		}
		if d, ok := req.(interfaces.JobEnqueueClaimableDelay); ok {
			if delay := d.ClaimableDelay(); delay > 0 {
				j.ClaimableAt = time.Now().Add(delay)
			}
		}
		stored, err := s.queue.Enqueue(ctx, *j)
		if err != nil {
			return nil, fmt.Errorf("job dispatch: enqueue %s: %w", req.Kind(), err)
		}
		out = append(out, stored)
	}
	return out, nil
}
