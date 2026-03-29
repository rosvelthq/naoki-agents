package issue_test

import (
	"testing"
	"time"

	"naokiagents/core/domain/issue"
)

func TestIsProcessable(t *testing.T) {
	tests := []struct {
		name  string
		issue issue.Issue
		want  bool
	}{
		{
			name: "complete issue is processable",
			issue: issue.Issue{
				Assignee:    "naoki",
				Title:       "Fix bug",
				Description: "There is a bug in X",
			},
			want: true,
		},
		{
			name: "missing assignee",
			issue: issue.Issue{
				Title:       "Fix bug",
				Description: "There is a bug in X",
			},
			want: false,
		},
		{
			name: "missing title",
			issue: issue.Issue{
				Assignee:    "naoki",
				Description: "There is a bug in X",
			},
			want: false,
		},
		{
			name: "missing description",
			issue: issue.Issue{
				Assignee: "naoki",
				Title:    "Fix bug",
			},
			want: false,
		},
		{
			name:  "empty issue",
			issue: issue.Issue{},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.issue.IsProcessable(); got != tt.want {
				t.Errorf("IsProcessable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMissingFields(t *testing.T) {
	tests := []struct {
		name  string
		issue issue.Issue
		want  []string
	}{
		{
			name:  "complete issue has no missing fields",
			issue: issue.Issue{Assignee: "naoki", Title: "Fix bug", Description: "Details"},
			want:  nil,
		},
		{
			name:  "missing assignee",
			issue: issue.Issue{Title: "Fix bug", Description: "Details"},
			want:  []string{"assignee"},
		},
		{
			name:  "missing title",
			issue: issue.Issue{Assignee: "naoki", Description: "Details"},
			want:  []string{"title"},
		},
		{
			name:  "missing description",
			issue: issue.Issue{Assignee: "naoki", Title: "Fix bug"},
			want:  []string{"description"},
		},
		{
			name:  "missing all",
			issue: issue.Issue{},
			want:  []string{"title", "description", "assignee"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.issue.MissingFields()
			if len(got) != len(tt.want) {
				t.Fatalf("MissingFields() = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("MissingFields()[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestCalculateUrgency(t *testing.T) {
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)

	t.Run("overdue urgent issue scores highest", func(t *testing.T) {
		past := now.Add(-24 * time.Hour)
		i := issue.Issue{Priority: issue.PriorityUrgent, DueDate: &past}
		score := i.CalculateUrgency(now)
		if score <= 0 {
			t.Errorf("expected positive score, got %d", score)
		}
	})

	t.Run("higher priority scores higher", func(t *testing.T) {
		low := issue.Issue{Priority: issue.PriorityLow}
		high := issue.Issue{Priority: issue.PriorityHigh}
		if low.CalculateUrgency(now) >= high.CalculateUrgency(now) {
			t.Error("high priority should score higher than low")
		}
	})

	t.Run("closer due date scores higher", func(t *testing.T) {
		soon := now.Add(12 * time.Hour)
		later := now.Add(30 * 24 * time.Hour)
		soonIssue := issue.Issue{Priority: issue.PriorityMedium, DueDate: &soon}
		laterIssue := issue.Issue{Priority: issue.PriorityMedium, DueDate: &later}
		if soonIssue.CalculateUrgency(now) <= laterIssue.CalculateUrgency(now) {
			t.Error("sooner due date should score higher")
		}
	})

	t.Run("no due date uses priority only", func(t *testing.T) {
		i := issue.Issue{Priority: issue.PriorityHigh}
		score := i.CalculateUrgency(now)
		expected := int(issue.PriorityHigh) * 100
		if score != expected {
			t.Errorf("expected %d, got %d", expected, score)
		}
	})
}

func TestStatusIsProcessable(t *testing.T) {
	processable := []issue.Status{issue.StatusBacklog, issue.StatusTodo}
	for _, s := range processable {
		if !s.IsProcessable() {
			t.Errorf("%s should be processable", s)
		}
	}

	notProcessable := []issue.Status{issue.StatusInProgress, issue.StatusDone, issue.StatusCancelled}
	for _, s := range notProcessable {
		if s.IsProcessable() {
			t.Errorf("%s should not be processable", s)
		}
	}
}

func TestParsePriority(t *testing.T) {
	tests := []struct {
		input string
		want  issue.Priority
	}{
		{"low", issue.PriorityLow},
		{"medium", issue.PriorityMedium},
		{"high", issue.PriorityHigh},
		{"urgent", issue.PriorityUrgent},
		{"unknown", issue.PriorityMedium},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := issue.ParsePriority(tt.input); got != tt.want {
				t.Errorf("ParsePriority(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
