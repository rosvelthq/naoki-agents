package reboot_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	rebootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/reboot"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
)

func TestExecute_RequiresEnvironmentID(t *testing.T) {
	uc := rebootenvironment.NewUseCase(
		rebootenvironment.Config{},
		&testutil.MockEnvironmentRepository{},
		&testutil.MockEnvironmentsProvider{},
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
		rebootenvironment.Config{}, repo, &testutil.MockEnvironmentsProvider{}, life, nil,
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
	rebootenvironment.NewUseCase(rebootenvironment.Config{}, nil, &testutil.MockEnvironmentsProvider{}, &stubLifecycle{}, nil)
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
