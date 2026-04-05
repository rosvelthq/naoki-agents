package conflict

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

type mockTracker struct {
	hasChanged bool
	remote     issue.Issue
}

func (m *mockTracker) HasChanged(_ context.Context, _ string, _ time.Time) (bool, error) {
	return m.hasChanged, nil
}
func (m *mockTracker) GetIssue(_ context.Context, _ string) (issue.Issue, error) {
	return m.remote, nil
}
func (m *mockTracker) FetchAssignedIssues(_ context.Context, _ string) ([]issue.Issue, error) {
	return nil, nil
}
func (m *mockTracker) GetSchema(_ context.Context, _ string) (json.RawMessage, error)   { return nil, nil }
func (m *mockTracker) UpdateStatus(_ context.Context, _ string, _ issue.Status) error    { return nil }
func (m *mockTracker) AddComment(_ context.Context, _ string, _ string) error            { return nil }
func (m *mockTracker) GetLabels(_ context.Context, _ string) ([]string, error)           { return nil, nil }
func (m *mockTracker) SetLabels(_ context.Context, _ string, _ []string) error           { return nil }
func (m *mockTracker) AddLabel(_ context.Context, _ string, _ string) error              { return nil }
func (m *mockTracker) RemoveLabel(_ context.Context, _ string, _ string) error           { return nil }
func (m *mockTracker) CheckRelevance(_ context.Context, _ string, _ time.Time) (issue.ChangeRelevance, error) {
	return issue.RelevanceNone, nil
}
func (m *mockTracker) GetClarificationState(_ context.Context, _ string) (issue.ClarificationState, error) {
	return issue.ClarificationNone, nil
}
func (m *mockTracker) RequestClarification(_ context.Context, _ string, _ []string) error { return nil }

var _ output.IssueTracker = (*mockTracker)(nil)

func TestConflictDetectionNoChange(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}

	now := time.Now().UTC()
	repo.Create(context.Background(), issue.Issue{
		ID:         "iss-1",
		ProjectID:  "proj-1",
		ExternalID: "ext-1",
		Source:     "notion",
		Status:     issue.StatusInProgress,
		SyncedAt:   &now,
		CreatedAt:  now,
		UpdatedAt:  now,
	})

	uc := NewDetectConflict(repo, logger)
	res, err := uc.Execute(context.Background(), Command{
		IssueID: "iss-1",
		Tracker: &mockTracker{hasChanged: false},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Action != ActionNone {
		t.Errorf("action = %q, want none", res.Action)
	}
}

func TestConflictDetectionRemoteContentUpdate(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}

	now := time.Now().UTC()
	repo.Create(context.Background(), issue.Issue{
		ID:         "iss-1",
		ProjectID:  "proj-1",
		ExternalID: "ext-1",
		Source:     "notion",
		Title:      "Original Title",
		Status:     issue.StatusInProgress,
		SyncedAt:   &now,
		CreatedAt:  now,
		UpdatedAt:  now,
	})

	remoteUpdated := now.Add(5 * time.Minute)
	uc := NewDetectConflict(repo, logger)
	res, err := uc.Execute(context.Background(), Command{
		IssueID: "iss-1",
		Tracker: &mockTracker{
			hasChanged: true,
			remote: issue.Issue{
				ExternalID:        "ext-1",
				Title:             "Updated By Human",
				Description:       "New description",
				Status:            issue.StatusInProgress,
				Priority:          issue.PriorityUrgent,
				ExternalUpdatedAt: &remoteUpdated,
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Action != ActionContentUpdated {
		t.Errorf("action = %q, want content_updated", res.Action)
	}

	// Verify content updated but status preserved.
	iss, _ := repo.Get(context.Background(), "iss-1")
	if iss.Title != "Updated By Human" {
		t.Errorf("title = %q, want %q", iss.Title, "Updated By Human")
	}
	if iss.Status != issue.StatusInProgress {
		t.Errorf("status = %q, want in_progress (preserved)", iss.Status)
	}
}

func TestConflictDetectionRemoteCancelled(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}

	now := time.Now().UTC()
	repo.Create(context.Background(), issue.Issue{
		ID:         "iss-1",
		ProjectID:  "proj-1",
		ExternalID: "ext-1",
		Source:     "notion",
		Title:      "Being Worked On",
		Status:     issue.StatusInProgress,
		SyncedAt:   &now,
		CreatedAt:  now,
		UpdatedAt:  now,
	})

	uc := NewDetectConflict(repo, logger)
	res, err := uc.Execute(context.Background(), Command{
		IssueID: "iss-1",
		Tracker: &mockTracker{
			hasChanged: true,
			remote: issue.Issue{
				ExternalID: "ext-1",
				Title:      "Being Worked On",
				Status:     issue.StatusCancelled,
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Action != ActionCancelled {
		t.Errorf("action = %q, want cancelled", res.Action)
	}

	iss, _ := repo.Get(context.Background(), "iss-1")
	if iss.Status != issue.StatusCancelled {
		t.Errorf("status = %q, want cancelled", iss.Status)
	}
}

func TestConflictDetectionSkipsNonInProgressIssues(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}

	now := time.Now().UTC()
	repo.Create(context.Background(), issue.Issue{
		ID:         "iss-1",
		ProjectID:  "proj-1",
		ExternalID: "ext-1",
		Source:     "notion",
		Status:     issue.StatusTodo,
		SyncedAt:   &now,
		CreatedAt:  now,
		UpdatedAt:  now,
	})

	uc := NewDetectConflict(repo, logger)
	res, err := uc.Execute(context.Background(), Command{
		IssueID: "iss-1",
		Tracker: &mockTracker{hasChanged: true},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Not in_progress — no conflict detection needed.
	if res.Action != ActionNone {
		t.Errorf("action = %q, want none", res.Action)
	}
}
