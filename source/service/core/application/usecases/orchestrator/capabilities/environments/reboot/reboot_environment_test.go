package reboot_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	rebootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/reboot"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
)

type retryStub struct {
	calls int
	err   error
}

func (s *retryStub) RetryApp(context.Context, string) error {
	s.calls++
	return s.err
}

func TestExecute_RequiresEnvironmentID(t *testing.T) {
	uc := rebootenvironment.NewUseCase(
		rebootenvironment.Config{}, &testutil.MockEnvironmentRepository{}, &retryStub{}, &stubLifecycle{}, nil,
	)
	if _, err := uc.Execute(context.Background(), rebootenvironment.Command{}); err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestExecute_HardRebootEnqueuesInsteadOfBlocking(t *testing.T) {
	repo := &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{ID: id, TicketID: "tkt-1", Status: domainenvironment.StatusRunning}, nil
		},
	}
	life := &stubLifecycle{rebootingStatus: string(domainenvironment.StatusRebooting)}
	retrier := &retryStub{}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, retrier, life, nil)

	resp, err := uc.Execute(context.Background(), rebootenvironment.Command{
		EnvironmentID: "env-1", Mode: rebootenvironment.ModeHard, CreatedBy: "acct-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != "env-1" || resp.Status != string(domainenvironment.StatusRebooting) {
		t.Fatalf("resp = %+v", resp)
	}
	if len(life.requested) != 1 || !life.requested[0].Reboot || life.requested[0].CreatedBy != "acct-1" {
		t.Fatalf("requested = %+v", life.requested)
	}
	if retrier.calls != 0 || life.tornDown != 0 || life.provisioned != 0 {
		t.Fatalf("hard reboot ran inline: retry=%d teardown=%d provision=%d", retrier.calls, life.tornDown, life.provisioned)
	}
}

func TestSoftReboot_RunsReadinessAndEndsReady(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := runningRepo(&writes)
	retrier := &retryStub{}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, retrier, &stubLifecycle{}, nil)

	resp, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatal(err)
	}
	if retrier.calls != 1 || resp.Status != string(domainenvironment.StatusRunning) {
		t.Fatalf("calls=%d resp=%+v", retrier.calls, resp)
	}
	if len(writes) != 2 || writes[0].AppStatus != domainenvironment.AppStatusStarting || writes[1].AppStatus != domainenvironment.AppStatusReady {
		t.Fatalf("writes = %+v", writes)
	}
	for _, write := range writes {
		if write.Status != domainenvironment.StatusRunning {
			t.Fatalf("soft retry changed infrastructure status: %+v", writes)
		}
	}
}

func TestSoftReboot_ReadinessFailureEndsAppError(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := runningRepo(&writes)
	retrier := &retryStub{err: errors.New("nothing listened on port 8080")}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, retrier, &stubLifecycle{}, nil)

	// The request succeeds: an app that still fails is reported in the row, not as an error.
	if _, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if retrier.calls != 1 || len(writes) != 2 {
		t.Fatalf("calls=%d writes=%+v", retrier.calls, writes)
	}
	failed := writes[1]
	if failed.Status != domainenvironment.StatusRunning || failed.AppStatus != domainenvironment.AppStatusError || failed.AppError == "" {
		t.Fatalf("failed row = %+v", failed)
	}
	// Session tools still see the failure through RetryApp.
	if err := uc.RetryApp(context.Background(), "env-1"); err == nil {
		t.Fatal("RetryApp: expected the app failure")
	}
}

func TestExecute_RejectsUnknownMode(t *testing.T) {
	var writes []domainenvironment.Environment
	repo := runningRepo(&writes)
	retrier := &retryStub{}
	uc := rebootenvironment.NewUseCase(rebootenvironment.Config{}, repo, retrier, &stubLifecycle{}, nil)
	if _, err := uc.Execute(context.Background(), rebootenvironment.Command{EnvironmentID: "env-1", Mode: "warm"}); err == nil {
		t.Fatal("expected unknown mode rejection")
	}
	if retrier.calls != 0 || len(writes) != 0 {
		t.Fatalf("unknown mode changed state: calls=%d writes=%+v", retrier.calls, writes)
	}
}

func TestNewUseCase_PanicsWithoutRepository(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	rebootenvironment.NewUseCase(rebootenvironment.Config{}, nil, &retryStub{}, &stubLifecycle{}, nil)
}

func runningRepo(writes *[]domainenvironment.Environment) *testutil.MockEnvironmentRepository {
	row := domainenvironment.Environment{ID: "env-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning, AppStatus: domainenvironment.AppStatusError}
	return &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, _ string) (*domainenvironment.Environment, error) {
			copy := row
			if len(*writes) > 0 {
				copy = (*writes)[len(*writes)-1]
			}
			return &copy, nil
		},
		UpdateFn: func(_ context.Context, env domainenvironment.Environment) error {
			*writes = append(*writes, env)
			return nil
		},
	}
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
	return interfaces.EnvironmentTeardownResult{EnvironmentID: req.EnvironmentID, Status: s.rebootingStatus}, nil
}
func (s *stubLifecycle) Teardown(context.Context, string) (interfaces.EnvironmentTeardownResult, error) {
	s.tornDown++
	return interfaces.EnvironmentTeardownResult{}, nil
}
