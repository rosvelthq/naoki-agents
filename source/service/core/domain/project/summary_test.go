package project_test

import (
	"testing"

	"naokiagents/service/core/domain/project"
)

func TestSummary_Struct(t *testing.T) {
	s := project.Summary{
		Name:         "my-project",
		Repositories: 3,
		IssTrackers:  2,
	}
	if s.Name != "my-project" {
		t.Errorf("Name = %q, want %q", s.Name, "my-project")
	}
	if s.Repositories != 3 {
		t.Errorf("Repositories = %d, want %d", s.Repositories, 3)
	}
	if s.IssTrackers != 2 {
		t.Errorf("IssTrackers = %d, want %d", s.IssTrackers, 2)
	}
}

func TestSummary_ZeroValue(t *testing.T) {
	var s project.Summary
	if s.Name != "" {
		t.Errorf("zero-value Name = %q, want empty", s.Name)
	}
	if s.Repositories != 0 {
		t.Errorf("zero-value Repositories = %d, want 0", s.Repositories)
	}
	if s.IssTrackers != 0 {
		t.Errorf("zero-value IssTrackers = %d, want 0", s.IssTrackers)
	}
}
