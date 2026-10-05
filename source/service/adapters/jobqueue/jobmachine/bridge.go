// Package jobmachinebridge is Naoki's [output.JobQueue] over a
// [jobmachine.Queue]: the queue service knows nothing of Naoki's domain, so
// this adapter translates the domain's job vocabulary (core/domain/job) to
// the service's and back, field by field, and maps the service's errors to
// the port's.
package jobmachinebridge

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/jobmachine"
)

var _ output.JobQueue = (*Queue)(nil)

// Queue is output.JobQueue over a jobmachine.Queue.
type Queue struct {
	q jobmachine.Queue
}

// New wraps q.
func New(q jobmachine.Queue) *Queue { return &Queue{q: q} }

func (b *Queue) Enqueue(ctx context.Context, j job.Job) (job.Job, error) {
	got, err := b.q.Enqueue(ctx, toJob(j))
	if err != nil {
		return job.Job{}, translate(err)
	}
	return fromJob(got), nil
}

func (b *Queue) Claim(ctx context.Context, workerID string, kinds []job.Kind) (job.Job, job.JobLog, error) {
	var ks []jobmachine.Kind
	if kinds != nil {
		ks = make([]jobmachine.Kind, len(kinds))
		for i, k := range kinds {
			ks[i] = jobmachine.Kind(k)
		}
	}
	j, l, err := b.q.Claim(ctx, workerID, ks)
	if err != nil {
		return job.Job{}, job.JobLog{}, translate(err)
	}
	return fromJob(j), fromLog(l), nil
}

func (b *Queue) ClaimCapped(ctx context.Context, workerID string, kind job.Kind, caps job.Caps) (job.Job, job.JobLog, error) {
	j, l, err := b.q.ClaimCapped(ctx, workerID, jobmachine.Kind(kind), jobmachine.Caps(caps))
	if err != nil {
		return job.Job{}, job.JobLog{}, translate(err)
	}
	return fromJob(j), fromLog(l), nil
}

func (b *Queue) Complete(ctx context.Context, lease job.Lease, logStatus job.LogStatus, note string, result json.RawMessage) error {
	return translate(b.q.Complete(ctx, jobmachine.Lease(lease), jobmachine.LogStatus(logStatus), note, result))
}

func (b *Queue) Fail(ctx context.Context, lease job.Lease, crashErr string, claimableAt time.Time) error {
	return translate(b.q.Fail(ctx, jobmachine.Lease(lease), crashErr, claimableAt))
}

func (b *Queue) Snooze(ctx context.Context, lease job.Lease, reason string, claimableAt time.Time) error {
	return translate(b.q.Snooze(ctx, jobmachine.Lease(lease), reason, claimableAt))
}

func (b *Queue) Cancel(ctx context.Context, jobID string) error {
	return translate(b.q.Cancel(ctx, jobID))
}

func (b *Queue) ListByKeys(ctx context.Context, keys []string, activeOnly bool) ([]job.Job, error) {
	jobs, err := b.q.ListByKeys(ctx, keys, activeOnly)
	if err != nil {
		return nil, translate(err)
	}
	return fromJobs(jobs), nil
}

func (b *Queue) GetByID(ctx context.Context, jobID string) (*job.Job, error) {
	j, err := b.q.GetByID(ctx, jobID)
	if err != nil {
		return nil, translate(err)
	}
	if j == nil {
		return nil, nil
	}
	out := fromJob(*j)
	return &out, nil
}

func (b *Queue) GetByIDs(ctx context.Context, jobIDs []string) (map[string]*job.Job, error) {
	m, err := b.q.GetByIDs(ctx, jobIDs)
	if err != nil {
		return nil, translate(err)
	}
	out := make(map[string]*job.Job, len(m))
	for id, j := range m {
		if j == nil {
			continue
		}
		conv := fromJob(*j)
		out[id] = &conv
	}
	return out, nil
}

func (b *Queue) TouchActivityBatch(ctx context.Context, jobIDs []string) error {
	return translate(b.q.TouchActivityBatch(ctx, jobIDs))
}

// ReclaimStaleRunning requeues RUNNING jobs whose worker heartbeat stopped
// and returns them for kind-specific cleanup. It is not part of
// [output.JobQueue]: only the host's startup sweep calls it.
func (b *Queue) ReclaimStaleRunning(ctx context.Context, staleBefore time.Time, note string) ([]job.Job, error) {
	jobs, err := b.q.ReclaimStaleRunning(ctx, staleBefore, note)
	if err != nil {
		return nil, translate(err)
	}
	return fromJobs(jobs), nil
}

func fromJobs(jobs []jobmachine.Job) []job.Job {
	if jobs == nil {
		return nil
	}
	out := make([]job.Job, len(jobs))
	for i, j := range jobs {
		out[i] = fromJob(j)
	}
	return out
}

func toJob(j job.Job) jobmachine.Job {
	return jobmachine.Job{
		ID:             j.ID,
		OrganizationID: j.OrganizationID,
		Idempotency:    j.Idempotency,
		Kind:           jobmachine.Kind(j.Kind),
		Status:         jobmachine.Status(j.Status),
		Payload:        j.Payload,
		Result:         j.Result,
		Priority:       j.Priority,
		LockKey:        j.LockKey,
		Attempt:        j.Attempt,
		MaxAttempts:    j.MaxAttempts,
		ClaimableAt:    j.ClaimableAt,
		ExpiresAt:      j.ExpiresAt,
		CreatedAt:      j.CreatedAt,
		LastActivityAt: j.LastActivityAt,
		LeaseID:        j.LeaseID,
		Keys:           j.Keys,
	}
}

func fromJob(j jobmachine.Job) job.Job {
	return job.Job{
		ID:             j.ID,
		OrganizationID: j.OrganizationID,
		Idempotency:    j.Idempotency,
		Kind:           job.Kind(j.Kind),
		Status:         job.Status(j.Status),
		Payload:        j.Payload,
		Result:         j.Result,
		Priority:       j.Priority,
		LockKey:        j.LockKey,
		Attempt:        j.Attempt,
		MaxAttempts:    j.MaxAttempts,
		ClaimableAt:    j.ClaimableAt,
		ExpiresAt:      j.ExpiresAt,
		CreatedAt:      j.CreatedAt,
		LastActivityAt: j.LastActivityAt,
		LeaseID:        j.LeaseID,
		Keys:           j.Keys,
	}
}

func toLog(l job.JobLog) jobmachine.JobLog {
	return jobmachine.JobLog{
		ID:             l.ID,
		JobID:          l.JobID,
		OrganizationID: l.OrganizationID,
		Status:         jobmachine.LogStatus(l.Status),
		Note:           l.Note,
		LockedBy:       l.LockedBy,
		LockedKey:      l.LockedKey,
		Attempt:        l.Attempt,
		StartedAt:      l.StartedAt,
		FinishedAt:     l.FinishedAt,
	}
}

func fromLog(l jobmachine.JobLog) job.JobLog {
	return job.JobLog{
		ID:             l.ID,
		JobID:          l.JobID,
		OrganizationID: l.OrganizationID,
		Status:         job.LogStatus(l.Status),
		Note:           l.Note,
		LockedBy:       l.LockedBy,
		LockedKey:      l.LockedKey,
		Attempt:        l.Attempt,
		StartedAt:      l.StartedAt,
		FinishedAt:     l.FinishedAt,
	}
}

// translate maps the service's sentinels to the port's. The sentinel itself
// becomes the port's; a wrapped one keeps its context text (with the
// sentinel's own text swapped for the port's) and matches both with
// errors.Is.
func translate(err error) error {
	switch {
	case err == nil:
		return nil
	case err == jobmachine.ErrNoJob:
		return output.ErrNoJob
	case err == jobmachine.ErrLeaseLost:
		return output.ErrLeaseLost
	case errors.Is(err, jobmachine.ErrNoJob):
		return &mapped{err: err, from: jobmachine.ErrNoJob, to: output.ErrNoJob}
	case errors.Is(err, jobmachine.ErrLeaseLost):
		return &mapped{err: err, from: jobmachine.ErrLeaseLost, to: output.ErrLeaseLost}
	}
	return err
}

type mapped struct{ err, from, to error }

func (m *mapped) Error() string {
	return strings.ReplaceAll(m.err.Error(), m.from.Error(), m.to.Error())
}
func (m *mapped) Unwrap() error { return m.err }
func (m *mapped) Is(target error) bool {
	return target == m.to
}
