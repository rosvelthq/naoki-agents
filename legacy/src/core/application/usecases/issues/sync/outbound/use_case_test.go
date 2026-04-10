package outboundsync

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

// mockTracker records UpdateStatus calls for verification.
type mockTracker struct {
	mu             sync.Mutex
	statusUpdates  map[string]issue.Status
	updateErr      error
}

func newMockTracker() *mockTracker {
	return &mockTracker{statusUpdates: make(map[string]issue.Status)}
}

func (m *mockTracker) UpdateStatus(_ context.Context, externalID string, status issue.Status) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.updateErr != nil {
		return m.updateErr
	}
	m.statusUpdates[externalID] = status
	return nil
}

func (m *mockTracker) FetchAssignedIssues(_ context.Context, _ string) ([]issue.Issue, error) {
	return nil, nil
}
func (m *mockTracker) GetIssue(_ context.Context, _ string) (issue.Issue, error) {
	return issue.Issue{}, nil
}
func (m *mockTracker) GetSchema(_ context.Context, _ string) (json.RawMessage, error)   { return nil, nil }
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

func TestOutboundSyncPushesStatusChanges(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}
	tracker := newMockTracker()
	uc := NewOutboundSync(repo, logger)

	syncedAt := time.Now().UTC().Add(-1 * time.Hour)
	updatedAt := time.Now().UTC() // updated_at > synced_at → needs push

	repo.Create(context.Background(), issue.Issue{
		ID:         "iss-1",
		ProjectID:  "proj-1",
		ExternalID: "ext-1",
		Source:     "notion",
		Status:     issue.StatusDone,
		SyncedAt:   &syncedAt,
		CreatedAt:  syncedAt,
		UpdatedAt:  updatedAt,
	})

	res, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Source:    "notion",
		Tracker:  tracker,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.StatusPushed != 1 {
		t.Errorf("pushed = %d, want 1", res.StatusPushed)
	}

	if status, ok := tracker.statusUpdates["ext-1"]; !ok {
		t.Error("expected status update for ext-1")
	} else if status != issue.StatusDone {
		t.Errorf("pushed status = %q, want done", status)
	}

	// synced_at should be updated after push.
	iss, _ := repo.Get(context.Background(), "iss-1")
	if iss.SyncedAt == nil || !iss.SyncedAt.After(syncedAt) {
		t.Error("synced_at should be bumped after outbound push")
	}
}

func TestOutboundSyncSkipsUpToDateIssues(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}
	tracker := newMockTracker()
	uc := NewOutboundSync(repo, logger)

	syncedAt := time.Now().UTC()
	updatedAt := syncedAt.Add(-1 * time.Minute) // updated_at < synced_at → already synced

	repo.Create(context.Background(), issue.Issue{
		ID:         "iss-1",
		ProjectID:  "proj-1",
		ExternalID: "ext-1",
		Source:     "notion",
		Status:     issue.StatusDone,
		SyncedAt:   &syncedAt,
		CreatedAt:  updatedAt,
		UpdatedAt:  updatedAt,
	})

	res, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Source:    "notion",
		Tracker:  tracker,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Skipped != 1 {
		t.Errorf("skipped = %d, want 1", res.Skipped)
	}
	if res.StatusPushed != 0 {
		t.Errorf("pushed = %d, want 0", res.StatusPushed)
	}

	if len(tracker.statusUpdates) != 0 {
		t.Error("no status updates expected")
	}
}

func TestOutboundSyncSkipsManualIssues(t *testing.T) {
	repo := testutil.NewMockRepo()
	logger := &testutil.MockLogger{}
	tracker := newMockTracker()
	uc := NewOutboundSync(repo, logger)

	now := time.Now().UTC()

	// Manual issue (source = "manual") — should not be pushed.
	repo.Create(context.Background(), issue.Issue{
		ID:        "iss-1",
		ProjectID: "proj-1",
		Source:    "manual",
		Status:    issue.StatusDone,
		CreatedAt: now,
		UpdatedAt: now,
	})

	res, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Source:    "notion",
		Tracker:  tracker,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Manual issue doesn't match source "notion" → skipped via source filter.
	if res.StatusPushed != 0 {
		t.Errorf("pushed = %d, want 0", res.StatusPushed)
	}
}
