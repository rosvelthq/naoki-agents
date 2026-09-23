package reboot_test

import (
	"context"
	"strings"
	"testing"

	"naokiagents/services/ecosystem"

	"naokiagents/service/core/application/interfaces"
	rebootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/reboot"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
)

func TestExecute_RequiresEnvironmentID(t *testing.T) {
	uc := rebootenvironment.NewUseCase(
		rebootenvironment.Config{},
		&testutil.MockEnvironmentRepository{},
		&testutil.MockEcosystem{},
		&stubLifecycle{},
		nil,
	)
	_, err := uc.Execute(context.Background(), rebootenvironment.Command{})
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestExecute_HardRebootEnqueuesInsteadOfBlocking(t *testing.T) {
	repo := &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{
				ID: id, TicketID: "tkt-1", Status: domainenvironment.StatusRunning,
			}, nil
		},
	}
	life := &stubLifecycle{rebootingStatus: string(domainenvironment.StatusRebooting)}
	uc := rebootenvironment.NewUseCase(
		rebootenvironment.Config{}, repo, &testutil.MockEcosystem{}, life, nil,
	)

	resp, err := uc.Execute(context.Background(), rebootenvironment.Command{
		EnvironmentID: "env-1", Mode: rebootenvironment.ModeHard, CreatedBy: "acct-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != "env-1" || resp.Status != string(domainenvironment.StatusRebooting) {
		t.Fatalf("resp = %+v", resp)
	}
	if len(life.requested) != 1 || !life.requested[0].Reboot {
		t.Fatalf("requested = %+v", life.requested)
	}
	if life.requested[0].CreatedBy != "acct-1" {
		t.Fatalf("created by = %q", life.requested[0].CreatedBy)
	}
	// Teardown plus provision runs for minutes; inline it would outlive the request.
	if life.tornDown != 0 || life.provisioned != 0 {
		t.Fatalf("hard reboot must not run inline: teardown=%d provision=%d", life.tornDown, life.provisioned)
	}
}

func TestNewUseCase_PanicsWithoutRepository(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	rebootenvironment.NewUseCase(rebootenvironment.Config{}, nil, &testutil.MockEcosystem{}, &stubLifecycle{}, nil)
}

type stubLifecycle struct {
	requested       []interfaces.EnvironmentTeardownRequest
	rebootingStatus string
	tornDown        int
	provisioned     int
}

func (s *stubLifecycle) Provision(context.Context, interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	s.provisioned++
	return nil, nil
}

func (s *stubLifecycle) ProvisionBooting(ctx context.Context, req interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return s.Provision(ctx, req)
}

func (s *stubLifecycle) RequestTeardown(_ context.Context, req interfaces.EnvironmentTeardownRequest) (interfaces.EnvironmentTeardownResult, error) {
	s.requested = append(s.requested, req)
	return interfaces.EnvironmentTeardownResult{
		EnvironmentID: req.EnvironmentID,
		Status:        s.rebootingStatus,
	}, nil
}

func (s *stubLifecycle) Teardown(context.Context, string) (interfaces.EnvironmentTeardownResult, error) {
	s.tornDown++
	return interfaces.EnvironmentTeardownResult{}, nil
}

// --- soft reboot ------------------------------------------------------------
//
// The soft path had no test. It is the one that touches units: it pulls and restarts
// inside workspaces that already exist, and it resolves them from the endpoints the
// environment stored rather than by asking a driver to list by label — a capability
// the remote protocol does not have.

func runningRepo(eps []domainenvironment.Endpoint, writes *[]domainenvironment.Environment) *testutil.MockEnvironmentRepository {
	return &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{ID: id, TicketID: "tkt-1", Status: domainenvironment.StatusRunning}, nil
		},
		ListEndpointsByEnvironmentIDFn: func(context.Context, string) ([]domainenvironment.Endpoint, error) {
			return eps, nil
		},
		UpdateFn: func(_ context.Context, env domainenvironment.Environment) error {
			*writes = append(*writes, env)
			return nil
		},
	}
}

type recordingEcosystems struct {
	calls  []string
	result func(ref ecosystem.UnitRef, argv []string) (ecosystem.ExecResult, error)
}

func (r *recordingEcosystems) Exec(_ context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	r.calls = append(r.calls, string(ref)+" "+strings.Join(cmd.Argv, " "))
	if r.result != nil {
		return r.result(ref, cmd.Argv)
	}
	return ecosystem.ExecResult{ExitCode: 0}, nil
}

func TestSoftReboot_PullsAndRestartsEachUnitOnce(t *testing.T) {
	var writes []domainenvironment.Environment
	// One container publishing two ports is two endpoint rows; pulling twice in the
	// same workspace is two round trips for one result.
	repo := runningRepo([]domainenvironment.Endpoint{
		{ContainerRef: "ctr-1", HostPort: 3000},
		{ContainerRef: "ctr-1", HostPort: 3001},
		{ContainerRef: "ctr-2", HostPort: 5432},
		{ContainerRef: " "},
	}, &writes)
	eco := &recordingEcosystems{}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, eco, &stubLifecycle{}, nil)

	resp, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != string(domainenvironment.StatusRunning) {
		t.Fatalf("status = %s", resp.Status)
	}
	if len(eco.calls) != 4 {
		t.Fatalf("expected a pull and a restart per distinct unit: %v", eco.calls)
	}
	for i, want := range []string{"ctr-1 ", "ctr-1 ", "ctr-2 ", "ctr-2 "} {
		if !strings.HasPrefix(eco.calls[i], want) {
			t.Fatalf("call %d = %q, want a %s call", i, eco.calls[i], want)
		}
	}
	if !strings.Contains(eco.calls[0], "git") || !strings.Contains(eco.calls[0], "pull") {
		t.Fatalf("first call per unit must be the pull: %q", eco.calls[0])
	}
	// The restart has to come after the pull, or the process restarts on the old tree
	// and the reboot reports success having changed nothing.
	if !strings.Contains(eco.calls[1], "naoki-run.restart") {
		t.Fatalf("second call per unit must be the restart: %q", eco.calls[1])
	}
	// REBOOTING first so the UI stops offering a live environment, RUNNING at the end.
	if len(writes) != 2 ||
		writes[0].Status != domainenvironment.StatusRebooting ||
		writes[1].Status != domainenvironment.StatusRunning {
		t.Fatalf("writes = %+v", writes)
	}
}

func TestSoftReboot_WithoutStoredUnitsFails(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := runningRepo(nil, &writes)
	eco := &recordingEcosystems{}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, eco, &stubLifecycle{}, nil)

	if _, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1"}); err == nil {
		t.Fatal("an environment with no known unit cannot be rebooted in place")
	}
	if len(eco.calls) != 0 {
		t.Fatalf("nothing to exec in: %v", eco.calls)
	}
	// A failed reboot must leave the row ERROR, not stuck in REBOOTING forever.
	if len(writes) != 2 || writes[1].Status != domainenvironment.StatusError || writes[1].LastError == "" {
		t.Fatalf("writes = %+v", writes)
	}
}

func TestSoftReboot_NonZeroPullIsAFailureNotASuccess(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := runningRepo([]domainenvironment.Endpoint{{ContainerRef: "ctr-1"}}, &writes)
	// A git pull that exits non-zero (conflict, detached head, no remote) returns no
	// transport error. Treating that as success reports a reboot that did not happen.
	eco := &recordingEcosystems{result: func(_ ecosystem.UnitRef, argv []string) (ecosystem.ExecResult, error) {
		if strings.Contains(strings.Join(argv, " "), "pull") {
			return ecosystem.ExecResult{ExitCode: 1, Stderr: "you have unstaged changes"}, nil
		}
		return ecosystem.ExecResult{}, nil
	}}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, eco, &stubLifecycle{}, nil)

	_, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1"})
	if err == nil {
		t.Fatal("expected the non-zero pull to surface")
	}
	if !strings.Contains(err.Error(), "unstaged changes") {
		t.Fatalf("the unit's own reason must reach the caller: %v", err)
	}
	// And the restart must not run: restarting on a tree that did not move is the
	// silent half of the failure.
	for _, c := range eco.calls {
		if strings.Contains(c, "naoki-run.restart") {
			t.Fatalf("restarted after a failed pull: %v", eco.calls)
		}
	}
	if len(writes) != 2 || writes[1].Status != domainenvironment.StatusError {
		t.Fatalf("writes = %+v", writes)
	}
}

func TestSoftReboot_UnreachableUnitNamesTheStepThatFailed(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := runningRepo([]domainenvironment.Endpoint{{ContainerRef: "ctr-1"}}, &writes)
	eco := &recordingEcosystems{result: func(ecosystem.UnitRef, []string) (ecosystem.ExecResult, error) {
		return ecosystem.ExecResult{}, ecosystem.Errorf(ecosystem.CodeNotFound, "Exec", "no such unit")
	}}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, eco, &stubLifecycle{}, nil)

	_, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1"})
	if err == nil {
		t.Fatal("expected the exec failure to surface")
	}
	// The pull is the first call, so the pull is what failed. Reporting the restart
	// instead sends whoever reads LastError to the wrong step — and the row keeps that
	// text, so the mislabel outlives the request.
	if !strings.Contains(err.Error(), "git pull") {
		t.Fatalf("error must name the step that failed: %v", err)
	}
	if len(eco.calls) != 1 {
		t.Fatalf("a unit that cannot be reached must not be asked twice: %v", eco.calls)
	}
	if len(writes) != 2 || writes[1].Status != domainenvironment.StatusError {
		t.Fatalf("writes = %+v", writes)
	}
	if !strings.Contains(writes[1].LastError, "git pull") {
		t.Fatalf("the stored reason must say what failed: %q", writes[1].LastError)
	}
}

func TestSoftReboot_NonZeroRestartIsAFailure(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := runningRepo([]domainenvironment.Endpoint{{ContainerRef: "ctr-1"}}, &writes)
	// The pull landed but the restart marker could not be written (read-only /tmp, a
	// dead shell). Reporting RUNNING then means the code is new on disk and the process
	// still serving the old one — the worst of the two outcomes, because it looks fine.
	eco := &recordingEcosystems{result: func(_ ecosystem.UnitRef, argv []string) (ecosystem.ExecResult, error) {
		if strings.Contains(strings.Join(argv, " "), "naoki-run.restart") {
			return ecosystem.ExecResult{ExitCode: 1}, nil
		}
		return ecosystem.ExecResult{}, nil
	}}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, eco, &stubLifecycle{}, nil)

	_, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1"})
	if err == nil {
		t.Fatal("expected the non-zero restart to surface")
	}
	if !strings.Contains(err.Error(), "touch restart") {
		t.Fatalf("error must name the restart: %v", err)
	}
	if len(writes) != 2 || writes[1].Status != domainenvironment.StatusError {
		t.Fatalf("writes = %+v", writes)
	}
}

func TestSoftReboot_UnreachableRestartIsAFailure(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := runningRepo([]domainenvironment.Endpoint{{ContainerRef: "ctr-1"}}, &writes)
	// The pull succeeded and the unit died between the two calls. A transport failure
	// carries no exit code, so a path that only reads ExitCode sees a zero and reports
	// a reboot that never restarted anything.
	eco := &recordingEcosystems{result: func(_ ecosystem.UnitRef, argv []string) (ecosystem.ExecResult, error) {
		if strings.Contains(strings.Join(argv, " "), "naoki-run.restart") {
			return ecosystem.ExecResult{}, ecosystem.Errorf(ecosystem.CodeUnavailable, "Exec", "unit went away")
		}
		return ecosystem.ExecResult{}, nil
	}}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, eco, &stubLifecycle{}, nil)

	_, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1"})
	if err == nil {
		t.Fatal("expected the unreachable restart to surface")
	}
	if !strings.Contains(err.Error(), "touch restart") || !strings.Contains(err.Error(), "unit went away") {
		t.Fatalf("error must name the step and carry the unit's reason: %v", err)
	}
	if len(writes) != 2 || writes[1].Status != domainenvironment.StatusError {
		t.Fatalf("writes = %+v", writes)
	}
}

func TestExecute_RejectsUnknownMode(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := runningRepo(nil, &writes)
	eco := &recordingEcosystems{}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, eco, &stubLifecycle{}, nil)

	if _, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1", Mode: "warm"}); err == nil {
		t.Fatal("expected an unknown mode to be rejected")
	}
	if len(writes) != 0 || len(eco.calls) != 0 {
		t.Fatalf("an unknown mode must change nothing: writes=%+v calls=%v", writes, eco.calls)
	}
}
