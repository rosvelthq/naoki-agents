// Package memory is the in-memory driver of [jobmachine.Queue].
//
// Used by tests and by hosts that run without a database. Contract parity
// with the Postgres driver is the point — same idempotency, transitions, and
// ErrNoJob on empty — and both pass the same conformance suite. No
// durability across process restarts; single-process mutex only. A
// caller's transaction rollback does not undo enqueues in this store.
package memory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"

	"naokiagents/services/jobmachine"
)

var _ jobmachine.Queue = (*Queue)(nil)

type Queue struct {
	mu   sync.Mutex
	seq  int
	jobs map[string]*jobmachine.Job
	logs map[string]*jobmachine.JobLog // keyed by log ID
	// now is overridable so tests can pin time without touching the clock.
	Now func() time.Time
}

func New() *Queue {
	return &Queue{
		jobs: map[string]*jobmachine.Job{},
		logs: map[string]*jobmachine.JobLog{},
		Now:  func() time.Time { return time.Now().UTC() },
	}
}

// Enqueue mirrors the Postgres adapter's idempotency semantics: a
// non-terminal row with the same idempotency is returned unchanged.
func (q *Queue) Enqueue(ctx context.Context, j jobmachine.Job) (jobmachine.Job, error) {
	if j.Idempotency == "" {
		return jobmachine.Job{}, errors.New("idempotency is required")
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	for _, existing := range q.jobs {
		if existing.Idempotency == j.Idempotency && !existing.Status.IsTerminal() {
			return *existing, nil
		}
	}

	q.seq++
	stored := j
	stored.ID = "job-" + strconv.Itoa(q.seq)
	stored.Status = jobmachine.StatusQueued
	stored.Attempt = 1
	if stored.MaxAttempts <= 0 {
		stored.MaxAttempts = jobmachine.DefaultMaxAttempts
	}
	if stored.CreatedAt.IsZero() {
		stored.CreatedAt = q.Now()
	}
	if stored.ClaimableAt.IsZero() {
		stored.ClaimableAt = q.Now()
	}
	if len(stored.Payload) == 0 {
		stored.Payload = []byte("{}")
	}
	if len(stored.Result) == 0 {
		stored.Result = []byte("{}")
	}
	q.jobs[stored.ID] = &stored
	return stored, nil
}

func (q *Queue) Claim(ctx context.Context, workerID string, kinds []jobmachine.Kind) (jobmachine.Job, jobmachine.JobLog, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	allowed := map[jobmachine.Kind]bool{}
	for _, k := range kinds {
		allowed[k] = true
	}
	return q.claimLocked(workerID, func(j *jobmachine.Job) bool {
		return len(allowed) == 0 || allowed[j.Kind]
	})
}

// ClaimCapped mirrors the Postgres capped claim: one kind, fewer than
// caps.Total RUNNING overall and fewer than caps.PerOrganization RUNNING in
// the candidate's organization (rows without organization count together).
func (q *Queue) ClaimCapped(ctx context.Context, workerID string, kind jobmachine.Kind, caps jobmachine.Caps) (jobmachine.Job, jobmachine.JobLog, error) {
	if caps.Total <= 0 || caps.PerOrganization <= 0 {
		return jobmachine.Job{}, jobmachine.JobLog{}, fmt.Errorf("claim capped: caps must be positive")
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	total := 0
	perOrg := map[string]int{}
	for _, j := range q.jobs {
		if j.Status == jobmachine.StatusRunning && j.Kind == kind {
			total++
			perOrg[j.OrganizationID]++
		}
	}
	if total >= caps.Total {
		return jobmachine.Job{}, jobmachine.JobLog{}, jobmachine.ErrNoJob
	}
	return q.claimLocked(workerID, func(j *jobmachine.Job) bool {
		return j.Kind == kind && perOrg[j.OrganizationID] < caps.PerOrganization
	})
}

// claimLocked picks the best claimable row that eligible accepts, gives it
// a new lease and records the lease's RUNNING log. Callers hold q.mu.
func (q *Queue) claimLocked(workerID string, eligible func(*jobmachine.Job) bool) (jobmachine.Job, jobmachine.JobLog, error) {
	runningKeys := map[string]bool{}
	for _, j := range q.jobs {
		if j.Status == jobmachine.StatusRunning && j.LockKey != "" {
			runningKeys[j.LockKey] = true
		}
	}
	now := q.Now()
	var pick *jobmachine.Job
	for _, j := range q.jobs {
		if j.Status != jobmachine.StatusQueued || !eligible(j) {
			continue
		}
		if j.ClaimableAt.After(now) {
			continue
		}
		if j.ExpiresAt != nil && !j.ExpiresAt.After(now) {
			continue
		}
		if j.LockKey != "" && runningKeys[j.LockKey] {
			continue
		}
		if pick == nil || higherPriority(j, pick) {
			pick = j
		}
	}
	if pick == nil {
		return jobmachine.Job{}, jobmachine.JobLog{}, jobmachine.ErrNoJob
	}

	q.seq++
	logEntry := &jobmachine.JobLog{
		ID:             "log-" + strconv.Itoa(q.seq),
		JobID:          pick.ID,
		OrganizationID: pick.OrganizationID,
		Status:         jobmachine.LogStatusRunning,
		LockedBy:       workerID,
		LockedKey:      pick.LockKey,
		Attempt:        pick.Attempt,
		StartedAt:      now,
	}
	q.logs[logEntry.ID] = logEntry
	pick.Status = jobmachine.StatusRunning
	pick.LeaseID = logEntry.ID
	pick.LastActivityAt = &now
	return *pick, *logEntry, nil
}

func higherPriority(candidate, current *jobmachine.Job) bool {
	if candidate.Priority != current.Priority {
		return candidate.Priority > current.Priority
	}
	return candidate.CreatedAt.Before(current.CreatedAt)
}

// heldLocked returns the job lease holds, or ErrLeaseLost. Callers hold q.mu.
func (q *Queue) heldLocked(lease jobmachine.Lease) (*jobmachine.Job, error) {
	j, ok := q.jobs[lease.JobID]
	if !ok {
		return nil, fmt.Errorf("job %s not found", lease.JobID)
	}
	if j.Status != jobmachine.StatusRunning || j.LeaseID != lease.ID {
		return nil, fmt.Errorf("job %s: %w", lease.JobID, jobmachine.ErrLeaseLost)
	}
	return j, nil
}

// closeLogLocked closes the lease's RUNNING log. Callers hold q.mu.
func (q *Queue) closeLogLocked(lease jobmachine.Lease, status jobmachine.LogStatus, note string) {
	l, ok := q.logs[lease.ID]
	if !ok || l.Status != jobmachine.LogStatusRunning {
		return
	}
	l.Status = status
	l.Note = note
	now := q.Now()
	l.FinishedAt = &now
}

func (q *Queue) Complete(ctx context.Context, lease jobmachine.Lease, logStatus jobmachine.LogStatus, note string, result json.RawMessage) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, err := q.heldLocked(lease)
	if err != nil {
		return err
	}
	j.Status = jobmachine.StatusFinished
	if len(result) > 0 {
		j.Result = result
	}
	q.closeLogLocked(lease, logStatus, note)
	return nil
}

func (q *Queue) Fail(ctx context.Context, lease jobmachine.Lease, crashErr string, claimableAt time.Time) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.failLocked(lease, crashErr, claimableAt)
}

// failLocked is Fail with q.mu held.
func (q *Queue) failLocked(lease jobmachine.Lease, crashErr string, claimableAt time.Time) error {
	j, err := q.heldLocked(lease)
	if err != nil {
		return err
	}
	j.Attempt++
	if j.Attempt >= j.MaxAttempts {
		j.Status = jobmachine.StatusFinished
	} else {
		j.Status = jobmachine.StatusQueued
		j.ClaimableAt = claimableAt
	}
	q.closeLogLocked(lease, jobmachine.LogStatusFailed, crashErr)
	return nil
}

func (q *Queue) Snooze(ctx context.Context, lease jobmachine.Lease, reason string, claimableAt time.Time) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, err := q.heldLocked(lease)
	if err != nil {
		return err
	}
	j.Status = jobmachine.StatusQueued
	j.ClaimableAt = claimableAt
	q.closeLogLocked(lease, jobmachine.LogStatusSnoozed, reason)
	return nil
}

func (q *Queue) Cancel(ctx context.Context, jobID string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.jobs[jobID]
	if !ok {
		return fmt.Errorf("job %s not found", jobID)
	}
	if j.Status.IsTerminal() {
		return nil
	}
	j.Status = jobmachine.StatusFinished
	for _, l := range q.logs {
		if l.JobID == jobID && l.Status == jobmachine.LogStatusRunning {
			l.Status = jobmachine.LogStatusCancelled
			now := q.Now()
			l.FinishedAt = &now
			break
		}
	}
	return nil
}

// GetByID returns the job with the given ID, or (nil, nil) when absent.
func (q *Queue) GetByID(_ context.Context, jobID string) (*jobmachine.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.jobs[jobID]
	if !ok {
		return nil, nil
	}
	cp := *j
	return &cp, nil
}

// GetByIDs returns jobs keyed by ID. Missing IDs are omitted.
func (q *Queue) GetByIDs(_ context.Context, jobIDs []string) (map[string]*jobmachine.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make(map[string]*jobmachine.Job, len(jobIDs))
	for _, id := range jobIDs {
		j, ok := q.jobs[id]
		if !ok {
			continue
		}
		cp := *j
		out[id] = &cp
	}
	return out, nil
}

// ListByKeys returns the jobs carrying any of keys, newest first; only
// QUEUED and RUNNING ones when activeOnly. No keys returns nothing.
func (q *Queue) ListByKeys(_ context.Context, keys []string, activeOnly bool) ([]jobmachine.Job, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	wanted := make(map[string]bool, len(keys))
	for _, k := range keys {
		wanted[k] = true
	}

	q.mu.Lock()
	defer q.mu.Unlock()
	var out []jobmachine.Job
	for _, j := range q.jobs {
		if activeOnly && j.Status != jobmachine.StatusQueued && j.Status != jobmachine.StatusRunning {
			continue
		}
		for _, k := range j.Keys {
			if wanted[k] {
				out = append(out, *j)
				break
			}
		}
	}
	// Newest first to match the postgres adapter; ids break ties the same way.
	sort.Slice(out, func(a, b int) bool {
		if !out[a].CreatedAt.Equal(out[b].CreatedAt) {
			return out[a].CreatedAt.After(out[b].CreatedAt)
		}
		return out[a].ID > out[b].ID
	})
	return out, nil
}

func (q *Queue) TouchActivityBatch(_ context.Context, jobIDs []string) error {
	if len(jobIDs) == 0 {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	now := q.Now()
	for _, id := range jobIDs {
		j, ok := q.jobs[id]
		if !ok || j.Status != jobmachine.StatusRunning {
			continue
		}
		t := now
		j.LastActivityAt = &t
	}
	return nil
}

// ReclaimStaleRunning requeues RUNNING jobs whose last activity is older than
// staleBefore: each one is failed under the lease it was read with. Returns
// the reclaimed jobs as they were before the failure.
func (q *Queue) ReclaimStaleRunning(_ context.Context, staleBefore time.Time, note string) ([]jobmachine.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var reclaimed []jobmachine.Job
	for _, j := range q.jobs {
		if j.Status != jobmachine.StatusRunning || j.LastActivityAt == nil || !j.LastActivityAt.Before(staleBefore) {
			continue
		}
		before := *j
		if err := q.failLocked(jobmachine.Lease{JobID: j.ID, ID: j.LeaseID}, note, q.Now()); err != nil {
			return reclaimed, fmt.Errorf("reclaim stale job %s: %w", j.ID, err)
		}
		reclaimed = append(reclaimed, before)
	}
	return reclaimed, nil
}

// Snapshot returns a copy of every stored job. Test-only.
func (q *Queue) Snapshot() []jobmachine.Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]jobmachine.Job, 0, len(q.jobs))
	for _, j := range q.jobs {
		out = append(out, *j)
	}
	return out
}
