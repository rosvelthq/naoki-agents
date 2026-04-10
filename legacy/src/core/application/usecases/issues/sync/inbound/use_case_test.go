package inboundsync

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

// mockTracker is a minimal IssueTracker for testing inbound sync.
type mockTracker struct {
	issues []issue.Issue
}

func (m *mockTracker) FetchAssignedIssues(_ context.Context, _ string) ([]issue.Issue, error) {
	return m.issues, nil
}
func (m *mockTracker) GetIssue(_ context.Context, externalID string) (issue.Issue, error) {
	for _, iss := range m.issues {
		if iss.ExternalID == externalID {
			return iss, nil
		}
	}
	return issue.Issue{}, nil
}
func (m *mockTracker) GetSchema(_ context.Context, _ string) (json.RawMessage, error)   { return nil, nil }
func (m *mockTracker) UpdateStatus(_ context.Context, _ string, _ issue.Status) error    { return nil }
func (m *mockTracker) AddComment(_ context.Context, _ string, _ string) error            { return nil }
func (m *mockTracker) GetLabels(_ context.Context, _ string) ([]string, error)           { return nil, nil }
func (m *mockTracker) SetLabels(_ context.Context, _ string, _ []string) error           { return nil }
func (m *mockTracker) AddLabel(_ context.Context, _ string, _ string) error              { return nil }
func (m *mockTracker) RemoveLabel(_ context.Context, _ string, _ string) error           { return nil }
func (m *mockTracker) HasChanged(_ context.Context, _ string, _ time.Time) (bool, error) { return false, nil }
func (m *mockTracker) CheckRelevance(_ context.Context, _ string, _ time.Time) (issue.ChangeRelevance, error) {
	return issue.RelevanceNone, nil
}
func (m *mockTracker) GetClarificationState(_ context.Context, _ string) (issue.ClarificationState, error) {
	return issue.ClarificationNone, nil
}
func (m *mockTracker) RequestClarification(_ context.Context, _ string, _ []string) error { return nil }

var _ output.IssueTracker = (*mockTracker)(nil)

func TestInboundSyncCreatesNewIssues(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}
	uc := NewInboundSync(repo, logger)

	now := time.Now().UTC()
	tracker := &mockTracker{
		issues: []issue.Issue{
			{ExternalID: "ext-1", Title: "Remote Issue 1", Status: issue.StatusTodo, Priority: issue.PriorityHigh, ExternalUpdatedAt: &now},
			{ExternalID: "ext-2", Title: "Remote Issue 2", Status: issue.StatusBacklog, Priority: issue.PriorityLow, ExternalUpdatedAt: &now},
		},
	}

	res, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Source:    "notion",
		AgentID:  "agent-1",
		Tracker:  tracker,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Created != 2 {
		t.Errorf("created = %d, want 2", res.Created)
	}
	if res.Updated != 0 {
		t.Errorf("updated = %d, want 0", res.Updated)
	}

	// Verify issues are in the repo.
	iss, err := repo.GetByExternalID(context.Background(), "proj-1", "notion", "ext-1")
	if err != nil {
		t.Fatalf("get by external ID: %v", err)
	}
	if iss.Title != "Remote Issue 1" {
		t.Errorf("title = %q, want %q", iss.Title, "Remote Issue 1")
	}
	if iss.SyncedAt == nil {
		t.Error("expected synced_at to be set")
	}
}

func TestInboundSyncUpdatesExistingIssue(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}
	uc := NewInboundSync(repo, logger)

	pastSync := time.Now().UTC().Add(-1 * time.Hour)
	remoteUpdated := time.Now().UTC()

	// Pre-populate an existing issue.
	repo.Create(context.Background(), issue.Issue{
		ID:         "internal-1",
		ProjectID:  "proj-1",
		ExternalID: "ext-1",
		Source:     "notion",
		Title:      "Old Title",
		Status:     issue.StatusTodo,
		Priority:   issue.PriorityMedium,
		SyncedAt:   &pastSync,
		CreatedAt:  pastSync,
		UpdatedAt:  pastSync,
	})

	tracker := &mockTracker{
		issues: []issue.Issue{
			{ExternalID: "ext-1", Title: "New Title", Description: "Updated desc", Status: issue.StatusTodo, Priority: issue.PriorityHigh, ExternalUpdatedAt: &remoteUpdated},
		},
	}

	res, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Source:    "notion",
		AgentID:  "agent-1",
		Tracker:  tracker,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Updated != 1 {
		t.Errorf("updated = %d, want 1", res.Updated)
	}

	iss, _ := repo.Get(context.Background(), "internal-1")
	if iss.Title != "New Title" {
		t.Errorf("title = %q, want %q", iss.Title, "New Title")
	}
	if iss.Priority != issue.PriorityHigh {
		t.Errorf("priority = %v, want high", iss.Priority)
	}
}

func TestInboundSyncSkipsWhenNoChanges(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}
	uc := NewInboundSync(repo, logger)

	syncTime := time.Now().UTC()
	// Remote updated_at is BEFORE synced_at — no change.
	remoteUpdated := syncTime.Add(-1 * time.Minute)

	repo.Create(context.Background(), issue.Issue{
		ID:         "internal-1",
		ProjectID:  "proj-1",
		ExternalID: "ext-1",
		Source:     "notion",
		Title:      "Existing",
		Status:     issue.StatusTodo,
		SyncedAt:   &syncTime,
		CreatedAt:  syncTime,
		UpdatedAt:  syncTime,
	})

	tracker := &mockTracker{
		issues: []issue.Issue{
			{ExternalID: "ext-1", Title: "Existing", Status: issue.StatusTodo, ExternalUpdatedAt: &remoteUpdated},
		},
	}

	res, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Source:    "notion",
		AgentID:  "agent-1",
		Tracker:  tracker,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Updated count includes the "no change" path which returns false, nil.
	// The issue was found but not actually modified, still counted as "updated" (0 change).
	if res.Updated != 1 {
		t.Errorf("updated = %d, want 1 (skipped update)", res.Updated)
	}

	// Title should remain unchanged.
	iss, _ := repo.Get(context.Background(), "internal-1")
	if iss.Title != "Existing" {
		t.Errorf("title should not have changed, got %q", iss.Title)
	}
}

func TestInboundSyncSkipsIssuesWithoutExternalID(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}
	uc := NewInboundSync(repo, logger)

	tracker := &mockTracker{
		issues: []issue.Issue{
			{ExternalID: "", Title: "No External ID"},
		},
	}

	res, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Source:    "notion",
		AgentID:  "agent-1",
		Tracker:  tracker,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Skipped != 1 {
		t.Errorf("skipped = %d, want 1", res.Skipped)
	}
}

func TestInboundSyncPreservesInProgressStatus(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}
	uc := NewInboundSync(repo, logger)

	pastSync := time.Now().UTC().Add(-1 * time.Hour)
	remoteUpdated := time.Now().UTC()

	// Issue is in_progress locally.
	repo.Create(context.Background(), issue.Issue{
		ID:         "internal-1",
		ProjectID:  "proj-1",
		ExternalID: "ext-1",
		Source:     "notion",
		Title:      "Working on it",
		Status:     issue.StatusInProgress,
		SyncedAt:   &pastSync,
		CreatedAt:  pastSync,
		UpdatedAt:  pastSync,
	})

	// Remote says it's still "todo" — but we're already in_progress locally.
	tracker := &mockTracker{
		issues: []issue.Issue{
			{ExternalID: "ext-1", Title: "Updated Title", Status: issue.StatusTodo, ExternalUpdatedAt: &remoteUpdated},
		},
	}

	_, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Source:    "notion",
		AgentID:  "agent-1",
		Tracker:  tracker,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	iss, _ := repo.Get(context.Background(), "internal-1")
	// Content updated, but status preserved.
	if iss.Title != "Updated Title" {
		t.Errorf("title = %q, want %q", iss.Title, "Updated Title")
	}
	if iss.Status != issue.StatusInProgress {
		t.Errorf("status = %q, want in_progress (preserved)", iss.Status)
	}
}
