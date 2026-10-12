package process_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/gitensure"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/process"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/services/ecosystem"
)

type lifeCount struct {
	teardownN int
}

func (l *lifeCount) Provision(context.Context, interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return nil, fmt.Errorf("unused")
}
func (l *lifeCount) ProvisionBooting(context.Context, interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return nil, fmt.Errorf("unused")
}
func (l *lifeCount) RequestTeardown(context.Context, interfaces.EnvironmentTeardownRequest) (interfaces.EnvironmentTeardownResult, error) {
	return interfaces.EnvironmentTeardownResult{}, nil
}
func (l *lifeCount) Teardown(context.Context, string) (interfaces.EnvironmentTeardownResult, error) {
	l.teardownN++
	return interfaces.EnvironmentTeardownResult{Status: "STOPPED"}, nil
}

type remapOp struct{ workspace string }

// Exec is the Ecosystems service's, addressing by ref instead of by container id.
// The body is unchanged: it still remaps /workspace onto a real directory, which is
// the only thing these tests ever wanted from it.
func (o *remapOp) Exec(_ context.Context, _ ecosystem.UnitRef, c ecosystem.Command) (ecosystem.ExecResult, error) {
	cmd := c.Argv
	return o.run(cmd)
}

// Declaration: these tests exercise git conflict resolution, not capabilities, so
// the fake declares nothing and the host offers no tools.
func (o *remapOp) Declaration() ecosystem.Declaration {
	return ecosystem.Declaration{Driver: "remap"}
}

func (o *remapOp) Renew(context.Context, ecosystem.EcosystemRef, time.Duration) error { return nil }

func (o *remapOp) run(cmd []string) (ecosystem.ExecResult, error) {
	if len(cmd) >= 3 && cmd[0] == "sh" && cmd[1] == "-c" {
		script := strings.ReplaceAll(cmd[2], "/workspace", o.workspace)
		out, err := exec.Command(cmd[0], cmd[1], script).CombinedOutput()
		res := ecosystem.ExecResult{Stdout: string(out), Stderr: string(out)}
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				res.ExitCode = ee.ExitCode()
				return res, nil
			}
			return res, err
		}
		return res, nil
	}
	args := append([]string(nil), cmd[1:]...)
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-C" {
			args[i+1] = o.workspace
		}
	}
	out, err := exec.Command(cmd[0], args...).CombinedOutput()
	res := ecosystem.ExecResult{Stdout: string(out), Stderr: string(out)}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			res.ExitCode = ee.ExitCode()
			return res, nil
		}
		return res, err
	}
	return res, nil
}

func TestExecute_RequiresTicketID(t *testing.T) {
	t.Parallel()
	uc := process.NewUseCase(
		&testutil.MockTicketRepository{},
		&testutil.MockTicketTrackerRepository{},
		&testutil.MockEnvironmentRepository{},
		&testutil.MockVCSRepositoryLinkRepository{},
		&lifeCount{},
		nil,
		nil,
		&remapOp{},
	)
	_, err := uc.Execute(context.Background(), process.Command{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_CleanMergePushesAndCloses(t *testing.T) {
	t.Parallel()
	ws := setupBehindWorkspace(t)
	envRow := &domainenvironment.Environment{
		ID:       "env-2",
		TicketID: "t-1",
		Branch:   "naoki/exec/t-1/1",
		Status:   domainenvironment.StatusRunning,
	}
	life := &lifeCount{}

	uc := process.NewUseCase(
		&testutil.MockTicketRepository{
			GetByIDFn: func(context.Context, string) (*ticket.Ticket, error) {
				return &ticket.Ticket{ID: "t-1", OrganizationID: "org-1", TicketTrackerID: "tr-1"}, nil
			},
		},
		&testutil.MockTicketTrackerRepository{
			GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
				return &tickettracker.TicketTracker{ID: "tr-1", OrganizationID: "org-1", ProjectID: "proj-1"}, nil
			},
		},
		&testutil.MockEnvironmentRepository{
			GetActiveByTicketIDFn: func(context.Context, string) (*domainenvironment.Environment, error) {
				return envRow, nil
			},
			GetByIDFn: func(context.Context, string) (*domainenvironment.Environment, error) {
				return envRow, nil
			},
			ListEndpointsByEnvironmentIDFn: func(context.Context, string) ([]domainenvironment.Endpoint, error) {
				return []domainenvironment.Endpoint{{ContainerName: "web", ContainerRef: "ref-1"}}, nil
			},
		},
		&testutil.MockVCSRepositoryLinkRepository{
			ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
				return []vcs.RepositoryLinkWithRepo{{
					Link:       vcs.RepositoryLink{DefaultBranch: "main"},
					Repository: vcs.Repository{ID: "repo-1", FullName: "acme/repo"},
				}}, nil
			},
		},
		life,
		nil,
		nil,
		&remapOp{workspace: ws},
	)

	resp, err := uc.Execute(context.Background(), process.Command{
		TicketID:   "t-1",
		BaseBranch: "main",
		HeadBranch: "naoki/exec/t-1/1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Code != gitensure.CodeBranchUpdated && resp.Code != gitensure.CodeOK {
		t.Fatalf("code = %s message=%s", resp.Code, resp.Message)
	}
	if !resp.Closed || life.teardownN != 1 {
		t.Fatalf("want closed+teardown; closed=%v teardownN=%d", resp.Closed, life.teardownN)
	}
}

func TestExecute_WrongBranchDoesNotReuse(t *testing.T) {
	t.Parallel()
	// RUNNING env on main must not be reused for exec sync (would false-OK).
	envRow := &domainenvironment.Environment{
		ID:       "env-wrong",
		TicketID: "t-1",
		Branch:   "main",
		Status:   domainenvironment.StatusRunning,
	}
	life := &lifeCount{}
	uc := process.NewUseCase(
		&testutil.MockTicketRepository{
			GetByIDFn: func(context.Context, string) (*ticket.Ticket, error) {
				return &ticket.Ticket{ID: "t-1", OrganizationID: "org-1", TicketTrackerID: "tr-1"}, nil
			},
		},
		&testutil.MockTicketTrackerRepository{
			GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
				return &tickettracker.TicketTracker{ID: "tr-1", OrganizationID: "org-1", ProjectID: "proj-1"}, nil
			},
		},
		&testutil.MockEnvironmentRepository{
			GetActiveByTicketIDFn: func(context.Context, string) (*domainenvironment.Environment, error) {
				return envRow, nil
			},
			ListEndpointsByEnvironmentIDFn: func(context.Context, string) ([]domainenvironment.Endpoint, error) {
				return []domainenvironment.Endpoint{{ContainerName: "web", ContainerRef: "ref-1"}}, nil
			},
		},
		&testutil.MockVCSRepositoryLinkRepository{
			ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
				return []vcs.RepositoryLinkWithRepo{{
					Link:       vcs.RepositoryLink{DefaultBranch: "main"},
					Repository: vcs.Repository{ID: "repo-1", FullName: "acme/repo"},
				}}, nil
			},
		},
		life,
		nil,
		nil,
		&remapOp{},
	)
	_, err := uc.Execute(context.Background(), process.Command{
		TicketID:   "t-1",
		BaseBranch: "main",
		HeadBranch: "naoki/exec/t-1/1",
	})
	if err == nil || !strings.Contains(err.Error(), "provision") {
		t.Fatalf("want provision after refusing wrong-branch reuse, got %v", err)
	}
	if life.teardownN != 0 {
		t.Fatalf("teardown should not run when ensureEnvironment fails before defer env: %d", life.teardownN)
	}
}

func setupBehindWorkspace(t *testing.T) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "remote.git")
	ws := filepath.Join(t.TempDir(), "workspace")
	branch := "naoki/exec/t-1/1"
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		if dir != "" {
			cmd = exec.Command("git", append([]string{"-C", dir}, args...)...)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("", "init", "--bare", bare)
	seed := filepath.Join(t.TempDir(), "seed")
	run("", "clone", bare, seed)
	run(seed, "config", "user.email", "t@example.com")
	run(seed, "config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(seed, "base.txt"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", "base.txt")
	run(seed, "commit", "-m", "base")
	run(seed, "branch", "-M", "main")
	run(seed, "checkout", "-b", branch)
	if err := os.WriteFile(filepath.Join(seed, "feature.txt"), []byte("feat"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", "feature.txt")
	run(seed, "commit", "-m", "feature")
	run(seed, "push", "origin", "main", branch)
	run(seed, "checkout", "main")
	if err := os.WriteFile(filepath.Join(seed, "base.txt"), []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", "base.txt")
	run(seed, "commit", "-m", "main advance")
	run(seed, "push", "origin", "main")
	run("", "clone", "--branch", branch, bare, ws)
	run(ws, "config", "user.email", "t@example.com")
	run(ws, "config", "user.name", "t")
	return ws
}

func TestExecute_ConflictAbortsAndCloses(t *testing.T) {
	t.Parallel()
	ws := setupConflictWorkspace(t)
	envRow := &domainenvironment.Environment{
		ID:       "env-1",
		TicketID: "t-1",
		Branch:   "naoki/exec/t-1/1",
		Status:   domainenvironment.StatusRunning,
	}
	life := &lifeCount{}

	uc := process.NewUseCase(
		&testutil.MockTicketRepository{
			GetByIDFn: func(context.Context, string) (*ticket.Ticket, error) {
				return &ticket.Ticket{ID: "t-1", OrganizationID: "org-1", TicketTrackerID: "tr-1"}, nil
			},
		},
		&testutil.MockTicketTrackerRepository{
			GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
				return &tickettracker.TicketTracker{ID: "tr-1", OrganizationID: "org-1", ProjectID: "proj-1"}, nil
			},
		},
		&testutil.MockEnvironmentRepository{
			GetActiveByTicketIDFn: func(context.Context, string) (*domainenvironment.Environment, error) {
				return envRow, nil
			},
			GetByIDFn: func(context.Context, string) (*domainenvironment.Environment, error) {
				return envRow, nil
			},
			ListEndpointsByEnvironmentIDFn: func(context.Context, string) ([]domainenvironment.Endpoint, error) {
				return []domainenvironment.Endpoint{{ContainerName: "web", ContainerRef: "ref-1"}}, nil
			},
		},
		&testutil.MockVCSRepositoryLinkRepository{
			ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
				return []vcs.RepositoryLinkWithRepo{{
					Link:       vcs.RepositoryLink{DefaultBranch: "main"},
					Repository: vcs.Repository{ID: "repo-1", FullName: "acme/repo"},
				}}, nil
			},
		},
		life,
		nil, // envBoot unused when RUNNING
		nil,
		&remapOp{workspace: ws},
	)

	resp, err := uc.Execute(context.Background(), process.Command{
		TicketID:   "t-1",
		BaseBranch: "main",
		HeadBranch: "naoki/exec/t-1/1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Code != gitensure.CodeMergeConflict {
		t.Fatalf("code = %s message=%s", resp.Code, resp.Message)
	}
	if !resp.Closed || life.teardownN != 1 {
		t.Fatalf("want closed+teardown; closed=%v teardownN=%d", resp.Closed, life.teardownN)
	}
	if _, err := os.Stat(filepath.Join(ws, ".git", "MERGE_HEAD")); err == nil {
		t.Fatal("MERGE_HEAD still present after conflict")
	}
}

func setupConflictWorkspace(t *testing.T) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "remote.git")
	ws := filepath.Join(t.TempDir(), "workspace")
	branch := "naoki/exec/t-1/1"
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		if dir != "" {
			cmd = exec.Command("git", append([]string{"-C", dir}, args...)...)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("", "init", "--bare", bare)
	seed := filepath.Join(t.TempDir(), "seed")
	run("", "clone", bare, seed)
	run(seed, "config", "user.email", "t@example.com")
	run(seed, "config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(seed, "conflict.txt"), []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", "conflict.txt")
	run(seed, "commit", "-m", "base")
	run(seed, "branch", "-M", "main")
	run(seed, "checkout", "-b", branch)
	if err := os.WriteFile(filepath.Join(seed, "conflict.txt"), []byte("feature"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", "conflict.txt")
	run(seed, "commit", "-m", "feature")
	run(seed, "push", "origin", "main", branch)
	run(seed, "checkout", "main")
	if err := os.WriteFile(filepath.Join(seed, "conflict.txt"), []byte("main"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", "conflict.txt")
	run(seed, "commit", "-m", "main")
	run(seed, "push", "origin", "main")
	run("", "clone", "--branch", branch, bare, ws)
	run(ws, "config", "user.email", "t@example.com")
	run(ws, "config", "user.name", "t")
	return ws
}
