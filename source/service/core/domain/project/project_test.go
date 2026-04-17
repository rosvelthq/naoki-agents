package project_test

import (
	"testing"

	"naokiagents/service/core/domain/project"
)

func TestProject_Struct(t *testing.T) {
	p := project.Project{
		ID:             "p-1",
		Name:           "my-project",
		OrganizationID: "org-1",
	}
	if p.ID != "p-1" {
		t.Errorf("ID = %q, want %q", p.ID, "p-1")
	}
	if p.Name != "my-project" {
		t.Errorf("Name = %q, want %q", p.Name, "my-project")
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
	if p.OrganizationID != "" {
		t.Errorf("zero-value OrganizationID = %q, want empty", p.OrganizationID)
	}
}

func TestRepository_BaseBranch(t *testing.T) {
	r := project.Repository{
		ID: "r-1", ProjectID: "p-1", LocalPath: "/x", Remote: "", BaseBranch: "develop",
	}
	if r.BaseBranch != "develop" {
		t.Errorf("BaseBranch = %q, want %q", r.BaseBranch, "develop")
	}
}
