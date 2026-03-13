package sqlite

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/job"
)

type jobRow struct {
	ID          string
	IssueID     string
	Status      string
	Phase       string
	Priority    int
	CreatedAt   string
	StartedAt   sql.NullString
	CompletedAt sql.NullString
	Error       sql.NullString
	TokensUsed  int64
	RetryCount  int
	LockedBy    sql.NullString
	LockedAt    sql.NullString
}

type checkpointRow struct {
	JobID           string
	Phase           string
	PlanSnapshot    string
	ProgressSummary string
	KeyDecisions    string // JSON array
	LastErrors      string // JSON array
	ToolOutputs     string // JSON array
	CreatedAt       string
}

func toJob(r jobRow) *job.Job {
	j := &job.Job{
		ID:         r.ID,
		IssueID:    r.IssueID,
		Status:     job.Status(r.Status),
		Phase:      job.Phase(r.Phase),
		Priority:   r.Priority,
		CreatedAt:  parseTime(r.CreatedAt),
		TokensUsed: r.TokensUsed,
		RetryCount: r.RetryCount,
	}
	if r.StartedAt.Valid {
		t := parseTime(r.StartedAt.String)
		j.StartedAt = &t
	}
	if r.CompletedAt.Valid {
		t := parseTime(r.CompletedAt.String)
		j.CompletedAt = &t
	}
	if r.Error.Valid {
		s := r.Error.String
		j.Error = &s
	}
	return j
}

func fromJob(j *job.Job) jobRow {
	r := jobRow{
		ID:         j.ID,
		IssueID:    j.IssueID,
		Status:     string(j.Status),
		Phase:      string(j.Phase),
		Priority:   j.Priority,
		CreatedAt:  formatTime(j.CreatedAt),
		TokensUsed: j.TokensUsed,
		RetryCount: j.RetryCount,
	}
	if j.StartedAt != nil {
		r.StartedAt = sql.NullString{String: formatTime(*j.StartedAt), Valid: true}
	}
	if j.CompletedAt != nil {
		r.CompletedAt = sql.NullString{String: formatTime(*j.CompletedAt), Valid: true}
	}
	if j.Error != nil {
		r.Error = sql.NullString{String: *j.Error, Valid: true}
	}
	return r
}

func toCheckpoint(r checkpointRow) (job.Checkpoint, error) {
	keyDecisions, err := unmarshalStrings(r.KeyDecisions)
	if err != nil {
		return job.Checkpoint{}, fmt.Errorf("unmarshal key_decisions: %w", err)
	}
	lastErrors, err := unmarshalStrings(r.LastErrors)
	if err != nil {
		return job.Checkpoint{}, fmt.Errorf("unmarshal last_errors: %w", err)
	}
	toolOutputs, err := unmarshalStrings(r.ToolOutputs)
	if err != nil {
		return job.Checkpoint{}, fmt.Errorf("unmarshal tool_outputs: %w", err)
	}
	return job.Checkpoint{
		Phase:           job.Phase(r.Phase),
		PlanSnapshot:    r.PlanSnapshot,
		ProgressSummary: r.ProgressSummary,
		KeyDecisions:    keyDecisions,
		LastErrors:      lastErrors,
		ToolOutputs:     toolOutputs,
		Timestamp:       parseTime(r.CreatedAt),
	}, nil
}

func fromCheckpoint(cp job.Checkpoint, jobID string) (checkpointRow, error) {
	keyDecisions, err := marshalStrings(cp.KeyDecisions)
	if err != nil {
		return checkpointRow{}, fmt.Errorf("marshal key_decisions: %w", err)
	}
	lastErrors, err := marshalStrings(cp.LastErrors)
	if err != nil {
		return checkpointRow{}, fmt.Errorf("marshal last_errors: %w", err)
	}
	toolOutputs, err := marshalStrings(cp.ToolOutputs)
	if err != nil {
		return checkpointRow{}, fmt.Errorf("marshal tool_outputs: %w", err)
	}
	return checkpointRow{
		JobID:           jobID,
		Phase:           string(cp.Phase),
		PlanSnapshot:    cp.PlanSnapshot,
		ProgressSummary: cp.ProgressSummary,
		KeyDecisions:    keyDecisions,
		LastErrors:      lastErrors,
		ToolOutputs:     toolOutputs,
		CreatedAt:       formatTime(cp.Timestamp),
	}, nil
}

func marshalStrings(ss []string) (string, error) {
	if ss == nil {
		ss = []string{}
	}
	b, err := json.Marshal(ss)
	if err != nil {
		return "", fmt.Errorf("json marshal string slice: %w", err)
	}
	return string(b), nil
}

func unmarshalStrings(s string) ([]string, error) {
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, fmt.Errorf("json unmarshal string slice: %w", err)
	}
	return out, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}
