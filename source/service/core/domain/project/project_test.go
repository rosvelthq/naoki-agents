package project_test

import (
	"testing"

	"naokiagents/service/core/domain/project"
)

func TestProject_Struct(t *testing.T) {
	p := project.Project{
		ID:             "p-1",
		Name:           "my-project",
		BaseBranch:     "main",
		OrganizationID: "org-1",
	}
	if p.ID != "p-1" {
		t.Errorf("ID = %q, want %q", p.ID, "p-1")
	}
	if p.Name != "my-project" {
		t.Errorf("Name = %q, want %q", p.Name, "my-project")
	}
	if p.BaseBranch != "main" {
		t.Errorf("BaseBranch = %q, want %q", p.BaseBranch, "main")
	}
	if p.OrganizationID != "org-1" {
		t.Errorf("OrganizationID = %q, want %q", p.OrganizationID, "org-1")
	}
}

func TestProject_ZeroValue(t *testing.T) {
	var p project.Project
	if p.ID != "" {
		t.Errorf("zero-value ID = %q, want empty", p.ID)
	}
	if p.Name != "" {
		t.Errorf("zero-value Name = %q, want empty", p.Name)
	}
	if p.BaseBranch != "" {
		t.Errorf("zero-value BaseBranch = %q, want empty", p.BaseBranch)
	}
	if p.OrganizationID != "" {
		t.Errorf("zero-value OrganizationID = %q, want empty", p.OrganizationID)
	}
}
