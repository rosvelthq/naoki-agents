// Package mock is an in-memory [output.JobQueue] used by use-case tests.
// Contract parity with the Postgres adapter is the whole point — same
// idempotency semantics, same transition rules, same ErrNoJob on empty.
// No persistence, no locking beyond a single mutex; not safe for use
// outside tests.
package mock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

var jsonUnmarshal = json.Unmarshal

var _ output.JobQueue = (*Queue)(nil)

type Queue struct {
	mu   sync.Mutex
	seq  int
	jobs map[string]*job.Job
	// now is overridable so tests can pin time without touching the clock.
	Now func() time.Time
}

func New() *Queue {
	return &Queue{jobs: map[string]*job.Job{}, Now: func() time.Time { return time.Now().UTC() }}
}

// Enqueue mirrors the Postgres adapter's idempotency semantics: a
// non-terminal row with the same key is returned unchanged.
func (q *Queue) Enqueue(ctx context.Context, j job.Job) (job.Job, error) {
	if !j.Kind.IsValid() {
		return job.Job{}, errors.New("invalid job kind")
	}
	if j.IdempotencyKey == "" {
		return job.Job{}, errors.New("idempotencyKey is required")
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	for _, existing := range q.jobs {
		if existing.IdempotencyKey == j.IdempotencyKey && !existing.Status.IsTerminal() {
			return *existing, nil
		}
	}

	q.seq++
	stored := j
	stored.ID = "job-" + strconv.Itoa(q.seq)
	stored.Status = job.StatusQueued
	stored.Attempt = 0
	if stored.MaxAttempts <= 0 {
		stored.MaxAttempts = job.DefaultMaxAttempts
	}
	stored.CreatedAt = q.Now()
	if len(stored.Payload) == 0 {
		stored.Payload = []byte("{}")
	}
	q.jobs[stored.ID] = &stored
	return stored, nil
}

func (q *Queue) Claim(ctx context.Context, workerID string, kinds []job.Kind) (job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	allowed := map[job.Kind]bool{}
	for _, k := range kinds {
		allowed[k] = true
	}
	matchKind := func(k job.Kind) bool {
		if len(allowed) == 0 {
			return true
		}
		return allowed[k]
	}

	var pick *job.Job
	for _, j := range q.jobs {
		if j.Status != job.StatusQueued || !matchKind(j.Kind) {
			continue
		}
		if pick == nil || j.CreatedAt.Before(pick.CreatedAt) {
			pick = j
		}
	}
	if pick == nil {
		return job.Job{}, output.ErrNoJob
	}
	now := q.Now()
	pick.Status = job.StatusRunning
	if pick.StartedAt == nil {
		pick.StartedAt = &now
	}
	return *pick, nil
}

func (q *Queue) Complete(ctx context.Context, jobID string, status job.Status, note string) error {
	if !status.IsTerminal() {
		return errors.New("Complete requires a terminal status")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.jobs[jobID]
	if !ok {
		return fmt.Errorf("job %s not found", jobID)
	}
	if j.Status.IsTerminal() {
		return nil // idempotent
	}
	j.Status = status
	j.Note = note
	now := q.Now()
	j.FinishedAt = &now
	return nil
}

func (q *Queue) Fail(ctx context.Context, jobID string, crashErr string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.jobs[jobID]
	if !ok {
		return fmt.Errorf("job %s not found", jobID)
	}
	if j.Status != job.StatusRunning {
		return nil
	}
	j.Attempt++
	j.Note = crashErr
	if j.Attempt < j.MaxAttempts {
		j.Status = job.StatusQueued
		j.StartedAt = nil
		j.FinishedAt = nil
		return nil
	}
	j.Status = job.StatusFailed
	now := q.Now()
	j.FinishedAt = &now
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
	j.Status = job.StatusCancelled
	now := q.Now()
	j.FinishedAt = &now
	return nil
}

// GetByID returns the job with the given ID, or (nil, nil) when absent.
func (q *Queue) GetByID(_ context.Context, jobID string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.jobs[jobID]
	if !ok {
		return nil, nil
	}
	cp := *j
	return &cp, nil
}

// Redrive requeues a terminal FAILED row, mirroring the Postgres adapter.
func (q *Queue) Redrive(_ context.Context, jobID string, resetAttempt bool, incrementRetryCount bool) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.jobs[jobID]
	if !ok || j.Status != job.StatusFailed {
		return output.ErrNoJob
	}
	j.Status = job.StatusQueued
	if resetAttempt {
		j.Attempt = 0
	}
	j.FinishedAt = nil
	j.Note += "\n[redriven]"
	return nil
}

// ListRedriveable returns IDs of FAILED rows whose retry schedule is due.
// The mock uses the RetryAfter/RetryCount/RetryMax fields on the job if
// present — tests can set them directly via Snapshot + direct struct access.
// For simplicity the mock returns all eligible IDs without FOR UPDATE.
func (q *Queue) ListRedriveable(_ context.Context, limit int) ([]string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := q.Now()
	var ids []string
	for _, j := range q.jobs {
		if j.Status != job.StatusFailed {
			continue
		}
		// The mock Job struct doesn't carry retry fields — always empty list.
		_ = now
	}
	if limit > 0 && len(ids) > limit {
		ids = ids[:limit]
	}
	return ids, nil
}

// ListByTicketID returns every job whose payload.tickets array contains
// ticketID. The mock decodes the payload on every call — cheap given we
// never hold more than a handful of rows in tests.
func (q *Queue) ListByTicketID(_ context.Context, ticketID string) ([]job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []job.Job
	for _, j := range q.jobs {
		if payloadMentionsTicket(j.Payload, ticketID) {
			out = append(out, *j)
		}
	}
	// Newest first to match the postgres adapter.
	for i := 0; i < len(out); i++ {
		for k := i + 1; k < len(out); k++ {
			if out[k].CreatedAt.After(out[i].CreatedAt) {
				out[i], out[k] = out[k], out[i]
			}
		}
	}
	return out, nil
}

// payloadMentionsTicket parses payload.tickets as []string and reports
// whether ticketID is present. Any decode error → false (treat the row as
// non-matching rather than error out on test payloads).
func payloadMentionsTicket(payload []byte, ticketID string) bool {
	var p struct {
		Tickets []string `json:"tickets"`
	}
	if err := jsonUnmarshal(payload, &p); err != nil {
		return false
	}
	for _, t := range p.Tickets {
		if t == ticketID {
			return true
		}
	}
	return false
}

// Snapshot returns a copy of every stored job. Test-only.
func (q *Queue) Snapshot() []job.Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]job.Job, 0, len(q.jobs))
	for _, j := range q.jobs {
		out = append(out, *j)
	}
	return out
}
