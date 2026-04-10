package project_test

import (
	"testing"

	"naokiagents/service/core/domain/project"
)

func TestRepository_LocalPath(t *testing.T) {
	r := project.Repository{
		ID:        "r-1",
		ProjectID: "p-1",
		LocalPath: "/home/user/repos/myproject",
	}
	if r.LocalPath != "/home/user/repos/myproject" {
		t.Errorf("LocalPath = %q, want %q", r.LocalPath, "/home/user/repos/myproject")
	}
	if r.Remote != "" {
		t.Errorf("Remote = %q, want empty for local-only repo", r.Remote)
	}
}

func TestRepository_Remote(t *testing.T) {
	r := project.Repository{
		ID:        "r-2",
		ProjectID: "p-1",
		Remote:    "https://github.com/org/repo.git",
	}
	if r.Remote != "https://github.com/org/repo.git" {
		t.Errorf("Remote = %q, want %q", r.Remote, "https://github.com/org/repo.git")
	}
	if r.LocalPath != "" {
		t.Errorf("LocalPath = %q, want empty for remote-only repo", r.LocalPath)
	}
}

func TestRepository_Both(t *testing.T) {
	r := project.Repository{
		ID:        "r-3",
		ProjectID: "p-1",
		LocalPath: "/home/user/repos/myproject",
		Remote:    "https://github.com/org/repo.git",
	}
	if r.LocalPath == "" {
		t.Error("LocalPath should be set")
	}
	if r.Remote == "" {
		t.Error("Remote should be set")
	}
}
