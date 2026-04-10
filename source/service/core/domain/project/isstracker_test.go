package project_test

import (
	"testing"

	"naokiagents/service/core/domain/project"
)

func TestIssTracker_Struct(t *testing.T) {
	it := project.IssTracker{
		ID:          "it-1",
		ProjectID:   "p-1",
		Adapter:     "github",
		DashboardID: "dash-1",
		Enabled:     true,
	}
	if it.ID != "it-1" {
		t.Errorf("ID = %q, want %q", it.ID, "it-1")
	}
	if it.ProjectID != "p-1" {
		t.Errorf("ProjectID = %q, want %q", it.ProjectID, "p-1")
	}
	if it.Adapter != "github" {
		t.Errorf("Adapter = %q, want %q", it.Adapter, "github")
	}
	if it.DashboardID != "dash-1" {
		t.Errorf("DashboardID = %q, want %q", it.DashboardID, "dash-1")
	}
	if !it.Enabled {
		t.Error("Enabled = false, want true")
	}
}

func TestIssTracker_DefaultEnabled(t *testing.T) {
	var it project.IssTracker
	if it.Enabled {
		t.Error("zero-value Enabled = true, want false")
	}
}
