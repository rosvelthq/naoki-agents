package nextprocessable

import (
	"context"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
)

func TestNextProcessablePicksHighestUrgency(t *testing.T) {
	repo := testutil.NewMockRepo()
	now := time.Now().UTC()

	// Low priority, no due date
	repo.Issues["iss-1"] = issue.Issue{
		ID:        "iss-1",
		ProjectID: "proj-1",
		Title:     "Low priority",
		Status:    issue.StatusTodo,
		Priority:  issue.PriorityLow,
		Labels:    []string{},
		Source:    "manual",
		CreatedAt: now,
		UpdatedAt: now,
	}

	// Urgent priority, overdue
	overdue := now.Add(-24 * time.Hour)
	repo.Issues["iss-2"] = issue.Issue{
		ID:        "iss-2",
		ProjectID: "proj-1",
		Title:     "Urgent overdue",
		Status:    issue.StatusTodo,
		Priority:  issue.PriorityUrgent,
		DueDate:   &overdue,
		Labels:    []string{},
		Source:    "manual",
		CreatedAt: now,
		UpdatedAt: now,
	}

	// Medium priority, due soon
	soon := now.Add(12 * time.Hour)
	repo.Issues["iss-3"] = issue.Issue{
		ID:        "iss-3",
		ProjectID: "proj-1",
		Title:     "Medium due soon",
		Status:    issue.StatusTodo,
		Priority:  issue.PriorityMedium,
		DueDate:   &soon,
		Labels:    []string{},
		Source:    "manual",
		CreatedAt: now,
		UpdatedAt: now,
	}

	uc := NewNextProcessable(repo)
	iss, found, err := uc.Execute(context.Background(), "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !found {
		t.Fatal("expected to find an issue")
	}
	// iss-2 should win: urgent (300) + overdue (400) = 700
	if iss.ID != "iss-2" {
		t.Errorf("picked %q, want iss-2 (urgent + overdue)", iss.ID)
	}
}

func TestNextProcessableEmptyQueue(t *testing.T) {
	repo := testutil.NewMockRepo()
	uc := NewNextProcessable(repo)

	_, found, err := uc.Execute(context.Background(), "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if found {
		t.Error("expected empty queue")
	}
}

func TestNextProcessableIgnoresNonTodo(t *testing.T) {
	repo := testutil.NewMockRepo()
	now := time.Now().UTC()

	repo.Issues["iss-1"] = issue.Issue{
		ID:        "iss-1",
		ProjectID: "proj-1",
		Title:     "Backlog",
		Status:    issue.StatusBacklog,
		Priority:  issue.PriorityUrgent,
		Labels:    []string{},
		Source:    "manual",
		CreatedAt: now,
		UpdatedAt: now,
	}
	repo.Issues["iss-2"] = issue.Issue{
		ID:        "iss-2",
		ProjectID: "proj-1",
		Title:     "Done",
		Status:    issue.StatusDone,
		Priority:  issue.PriorityUrgent,
		Labels:    []string{},
		Source:    "manual",
		CreatedAt: now,
		UpdatedAt: now,
	}

	uc := NewNextProcessable(repo)
	_, found, err := uc.Execute(context.Background(), "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if found {
		t.Error("expected no processable issues")
	}
}

func TestNextProcessableMissingProject(t *testing.T) {
	uc := NewNextProcessable(testutil.NewMockRepo())
	_, _, err := uc.Execute(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty project_id")
	}
}
