// Package memory is an in-memory [output.JobQueue].
//
// Used by use-case/adapter tests and by INTERNAL__JOBS__DRIVER=memory at
// bootstrap. Contract parity with the Postgres adapter is the point — same
// idempotency, transitions, and ErrNoJob on empty. No durability across
// process restarts; single-process mutex only. Domain TX rollback does not
// undo enqueues in this store.
package memory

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
var _ output.ExecutionJobClaimer = (*Queue)(nil)

type Queue struct {
	mu   sync.Mutex
	seq  int
	jobs map[string]*job.Job
	logs map[string]*job.JobLog // keyed by log ID
	// now is overridable so tests can pin time without touching the clock.
	Now func() time.Time
	// TicketOrg resolves ticket_id to organization_id for ClaimExecution when
	// the job row has no OrganizationID. Prefer j.OrganizationID (set by
	// job dispatch). When both are absent, the job is unclaimable.
	TicketOrg func(ticketID string) (orgID string, ok bool)
	// ProjectRepos resolves a project_id to its linked repository_ids for
	// ListActiveByProjectID. When nil, only REPOSITORY_INITIALIZATION jobs
	// (which carry project_id directly) can match a project.
	ProjectRepos func(ctx context.Context, projectID string) ([]string, error)
}

func New() *Queue {
	return &Queue{
		jobs: map[string]*job.Job{},
		logs: map[string]*job.JobLog{},
		Now:  func() time.Time { return time.Now().UTC() },
	}
}

// Enqueue mirrors the Postgres adapter's idempotency semantics: a
// non-terminal row with the same idempotency is returned unchanged.
func (q *Queue) Enqueue(ctx context.Context, j job.Job) (job.Job, error) {
	if j.Idempotency == "" {
		return job.Job{}, errors.New("idempotency is required")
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
	stored.Status = job.StatusQueued
	stored.Attempt = 1
	if stored.MaxAttempts <= 0 {
		stored.MaxAttempts = job.DefaultMaxAttempts
	}
	if stored.CreatedAt.IsZero() {
		stored.CreatedAt = q.Now()
	}
	stored.ClaimableAt = q.Now()
	if len(stored.Payload) == 0 {
		stored.Payload = []byte("{}")
	}
	if len(stored.Result) == 0 {
		stored.Result = []byte("{}")
	}
	q.jobs[stored.ID] = &stored
	return stored, nil
}

func (q *Queue) Claim(ctx context.Context, workerID string, kinds []job.Kind) (job.Job, job.JobLog, error) {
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

	now := q.Now()
	var pick *job.Job
	for _, j := range q.jobs {
		if j.Status != job.StatusQueued || !matchKind(j.Kind) {
			continue
		}
		if j.ClaimableAt.After(now) {
			continue
		}
		if j.ExpiresAt != nil && !j.ExpiresAt.After(now) {
			continue
		}
		// Lock-key exclusion: check running logs for conflicting lock_key.
		if j.LockKey != "" {
			conflict := false
			for _, l := range q.logs {
				if l.Status == job.LogStatusRunning && l.LockedKey == j.LockKey {
					conflict = true
					break
				}
			}
			if conflict {
				continue
			}
		}
		if pick == nil || higherPriority(j, pick) {
			pick = j
		}
	}
	if pick == nil {
		return job.Job{}, job.JobLog{}, output.ErrNoJob
	}
	pick.Status = job.StatusRunning
	now = q.Now()
	pick.LastActivityAt = &now

	q.seq++
	logEntry := &job.JobLog{
		ID:        "log-" + strconv.Itoa(q.seq),
		JobID:     pick.ID,
		Status:    job.LogStatusRunning,
		LockedBy:  workerID,
		LockedKey: pick.LockKey,
		Attempt:   pick.Attempt,
		StartedAt: now,
	}
	q.logs[logEntry.ID] = logEntry
	return *pick, *logEntry, nil
}

func higherPriority(candidate, current *job.Job) bool {
	if candidate.Priority != current.Priority {
		return candidate.Priority > current.Priority
	}
	return candidate.CreatedAt.Before(current.CreatedAt)
}

// ClaimExecution mirrors Postgres execution claim caps. Organization is taken
// from the job row when set; otherwise TicketOrg(payload ticket) is used.
func (q *Queue) ClaimExecution(ctx context.Context, workerID string, perOrgCap, totalCap int) (job.Job, job.JobLog, error) {
	if perOrgCap <= 0 || totalCap <= 0 {
		return job.Job{}, job.JobLog{}, fmt.Errorf("claim execution: caps must be positive")
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	globalRunning := 0
	orgRunning := map[string]int{}
	for _, j := range q.jobs {
		if j.Status != job.StatusRunning || j.Kind != job.KindExecution {
			continue
		}
		globalRunning++
		if orgID, ok := q.executionOrg(j); ok {
			orgRunning[orgID]++
		}
	}
	if globalRunning >= totalCap {
		return job.Job{}, job.JobLog{}, output.ErrNoJob
	}

	now := q.Now()
	var pick *job.Job
	for _, j := range q.jobs {
		if j.Status != job.StatusQueued || j.Kind != job.KindExecution {
			continue
		}
		if j.ClaimableAt.After(now) {
			continue
		}
		if j.ExpiresAt != nil && !j.ExpiresAt.After(now) {
			continue
		}
		if j.LockKey != "" {
			conflict := false
			for _, l := range q.logs {
				if l.Status == job.LogStatusRunning && l.LockedKey == j.LockKey {
					conflict = true
					break
				}
			}
			if conflict {
				continue
			}
		}
		orgID, ok := q.executionOrg(j)
		if !ok {
			continue
		}
		if orgRunning[orgID] >= perOrgCap {
			continue
		}
		if pick == nil || higherPriority(j, pick) {
			pick = j
		}
	}
	if pick == nil {
		return job.Job{}, job.JobLog{}, output.ErrNoJob
	}
	pick.Status = job.StatusRunning
	now = q.Now()
	pick.LastActivityAt = &now

	q.seq++
	logEntry := &job.JobLog{
		ID:        "log-" + strconv.Itoa(q.seq),
		JobID:     pick.ID,
		Status:    job.LogStatusRunning,
		LockedBy:  workerID,
		LockedKey: pick.LockKey,
		Attempt:   pick.Attempt,
		StartedAt: now,
	}
	q.logs[logEntry.ID] = logEntry
	return *pick, *logEntry, nil
}

func (q *Queue) executionOrg(j *job.Job) (string, bool) {
	if j.OrganizationID != "" {
		return j.OrganizationID, true
	}
	if q.TicketOrg == nil {
		return "", false
	}
	ticketID, ok := executionTicketIDFromPayload(j.Payload)
	if !ok {
		return "", false
	}
	return q.TicketOrg(ticketID)
}

func executionTicketIDFromPayload(payload []byte) (string, bool) {
	var p struct {
		TicketID string   `json:"ticket_id"`
		Tickets  []string `json:"tickets"`
	}
	if err := jsonUnmarshal(payload, &p); err != nil {
		return "", false
	}
	if p.TicketID != "" {
		return p.TicketID, true
	}
	if len(p.Tickets) == 1 && p.Tickets[0] != "" {
		return p.Tickets[0], true
	}
	return "", false
}

func (q *Queue) Complete(ctx context.Context, jobID string, logStatus job.LogStatus, note string, result json.RawMessage) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.jobs[jobID]
	if !ok {
		return fmt.Errorf("job %s not found", jobID)
	}
	if j.Status.IsTerminal() {
		return nil // idempotent
	}
	j.Status = job.StatusFinished
	if len(result) > 0 {
		j.Result = result
	}
	for _, l := range q.logs {
		if l.JobID == jobID && l.Status == job.LogStatusRunning {
			l.Status = logStatus
			l.Note = note
			now := q.Now()
			l.FinishedAt = &now
			break
		}
	}
	return nil
}

func (q *Queue) Fail(ctx context.Context, jobID string, crashErr string, claimableAt time.Time) error {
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
	if j.Attempt >= j.MaxAttempts {
		j.Status = job.StatusFinished
	} else {
		j.Status = job.StatusQueued
		j.ClaimableAt = claimableAt
	}
	for _, l := range q.logs {
		if l.JobID == jobID && l.Status == job.LogStatusRunning {
			l.Status = job.LogStatusFailed
			l.Note = crashErr
			now := q.Now()
			l.FinishedAt = &now
			break
		}
	}
	return nil
}

func (q *Queue) Snooze(ctx context.Context, jobID string, reason string, claimableAt time.Time) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.jobs[jobID]
	if !ok {
		return fmt.Errorf("job %s not found", jobID)
	}
	if j.Status != job.StatusRunning {
		return nil
	}
	j.Status = job.StatusQueued
	j.ClaimableAt = claimableAt
	for _, l := range q.logs {
		if l.JobID == jobID && l.Status == job.LogStatusRunning {
			l.Status = job.LogStatusSnoozed
			l.Note = reason
			now := q.Now()
			l.FinishedAt = &now
			break
		}
	}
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
	j.Status = job.StatusFinished
	for _, l := range q.logs {
		if l.JobID == jobID && l.Status == job.LogStatusRunning {
			l.Status = job.LogStatusCancelled
			now := q.Now()
			l.FinishedAt = &now
			break
		}
	}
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

// GetByIDs returns jobs keyed by ID. Missing IDs are omitted.
func (q *Queue) GetByIDs(_ context.Context, jobIDs []string) (map[string]*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make(map[string]*job.Job, len(jobIDs))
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

// ListByTicketID returns every job whose payload.tickets array contains
// ticketID, newest first.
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

// ListActiveByProjectID mirrors the Postgres adapter: QUEUED/RUNNING jobs
// where REPOSITORY_INITIALIZATION matches payload.project_id and
// NAOKIFILE_EVALUATION matches a repository_id resolved via ProjectRepos.
func (q *Queue) ListActiveByProjectID(ctx context.Context, projectID string) ([]job.Job, error) {
	repoIDs := map[string]bool{}
	if q.ProjectRepos != nil {
		ids, err := q.ProjectRepos(ctx, projectID)
		if err != nil {
			return nil, fmt.Errorf("list active jobs by project: resolve repos: %w", err)
		}
		for _, id := range ids {
			repoIDs[id] = true
		}
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	var out []job.Job
	for _, j := range q.jobs {
		if j.Status != job.StatusQueued && j.Status != job.StatusRunning {
			continue
		}
		switch j.Kind {
		case job.KindRepositoryInitialization:
			if payloadStringField(j.Payload, "project_id") == projectID {
				out = append(out, *j)
			}
		case job.KindNaokifileEvaluation:
			if repoIDs[payloadStringField(j.Payload, "repository_id")] {
				out = append(out, *j)
			}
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

func (q *Queue) TouchActivityBatch(_ context.Context, jobIDs []string) error {
	if len(jobIDs) == 0 {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	now := q.Now()
	for _, id := range jobIDs {
		j, ok := q.jobs[id]
		if !ok || j.Status != job.StatusRunning {
			continue
		}
		t := now
		j.LastActivityAt = &t
	}
	return nil
}

func payloadStringField(payload []byte, field string) string {
	var p map[string]any
	if err := jsonUnmarshal(payload, &p); err != nil {
		return ""
	}
	if v, ok := p[field].(string); ok {
		return v
	}
	return ""
}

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
