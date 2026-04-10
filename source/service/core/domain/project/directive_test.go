package project_test

import (
	"testing"

	"naokiagents/service/core/domain/project"
)

func TestDirectiveKind_Values(t *testing.T) {
	tests := []struct {
		kind project.DirectiveKind
		want string
	}{
		{project.DirectiveCommand, "COMMAND"},
		{project.DirectiveConvention, "CONVENTION"},
		{project.DirectiveRule, "RULE"},
		{project.DirectiveWorkflow, "WORKFLOW"},
		{project.DirectiveGuide, "GUIDE"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if string(tt.kind) != tt.want {
				t.Errorf("got %q, want %q", tt.kind, tt.want)
			}
		})
	}
}

func TestDirectiveKind_Distinct(t *testing.T) {
	kinds := []project.DirectiveKind{
		project.DirectiveCommand,
		project.DirectiveConvention,
		project.DirectiveRule,
		project.DirectiveWorkflow,
		project.DirectiveGuide,
	}
	seen := make(map[project.DirectiveKind]bool)
	for _, k := range kinds {
		if seen[k] {
			t.Errorf("duplicate DirectiveKind: %q", k)
		}
		seen[k] = true
	}
}

func TestDirective_Struct(t *testing.T) {
	d := project.Directive{
		ID:        "d-1",
		ProjectID: "p-1",
		Kind:      project.DirectiveCommand,
		Name:      "build",
		Content:   "go build ./...",
	}
	if d.ID != "d-1" {
		t.Errorf("ID = %q, want %q", d.ID, "d-1")
	}
	if d.ProjectID != "p-1" {
		t.Errorf("ProjectID = %q, want %q", d.ProjectID, "p-1")
	}
	if d.Kind != project.DirectiveCommand {
		t.Errorf("Kind = %q, want %q", d.Kind, project.DirectiveCommand)
	}
	if d.Name != "build" {
		t.Errorf("Name = %q, want %q", d.Name, "build")
	}
	if d.Content != "go build ./..." {
		t.Errorf("Content = %q, want %q", d.Content, "go build ./...")
	}
}
