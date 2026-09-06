package teardown_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	teardownenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/teardown"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

func TestExecute_TearsDownTargetedEnvironment(t *testing.T) {
	repo := repoWith(&domainenvironment.Environment{
		ID: "env-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning,
	})
	life := &fakeLifecycle{}
	uc := teardownenvironment.NewUseCase(teardownenvironment.Config{}, repo, life)

	res, err := uc.Execute(context.Background(), teardownenvironment.Command{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(life.tornDown) != 1 || life.tornDown[0] != "env-1" {
		t.Fatalf("torn down = %v", life.tornDown)
	}
	if len(life.provisioned) != 0 {
		t.Fatalf("must not provision without reboot: %v", life.provisioned)
	}
	if res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("status = %s", res.Status)
	}
}

func TestExecute_UnknownEnvironmentIsIdempotent(t *testing.T) {
	uc := teardownenvironment.NewUseCase(
		teardownenvironment.Config{}, &testutil.MockEnvironmentRepository{}, &fakeLifecycle{},
	)
	res, err := uc.Execute(context.Background(), teardownenvironment.Command{EnvironmentID: "gone"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("status = %s", res.Status)
	}
}

func TestExecute_TicketScopeSkipsTerminalEnvironments(t *testing.T) {
	repo := &testutil.MockEnvironmentRepository{
		ListFn: func(_ context.Context, filter output.EnvironmentListFilter) ([]domainenvironment.Environment, int, error) {
			if filter.TicketID != "tkt-1" {
				t.Fatalf("filter = %+v", filter)
			}
			return []domainenvironment.Environment{
				{ID: "env-old", Status: domainenvironment.StatusStopped},
				{ID: "env-live", Status: domainenvironment.StatusRunning},
			}, 2, nil
		},
	}
	life := &fakeLifecycle{}
	uc := teardownenvironment.NewUseCase(teardownenvironment.Config{}, repo, life)

	if _, err := uc.Execute(context.Background(), teardownenvironment.Command{TicketID: "tkt-1"}); err != nil {
		t.Fatal(err)
	}
	if len(life.tornDown) != 1 || life.tornDown[0] != "env-live" {
		t.Fatalf("torn down = %v", life.tornDown)
	}
}

func TestExecute_RebootProvisionsReplacementFromBlueprint(t *testing.T) {
	repo := repoWith(&domainenvironment.Environment{
		ID: "env-1", OrganizationID: "org-1", ProjectID: "prj-1", TicketID: "tkt-1",
		RepositoryID: "repo-1", Branch: "main", Status: domainenvironment.StatusRebooting,
		CreatedBy: "acct-old",
	})
	life := &fakeLifecycle{replacement: &domainenvironment.Environment{
		ID: "env-2", Status: domainenvironment.StatusBooting,
	}}
	uc := teardownenvironment.NewUseCase(teardownenvironment.Config{}, repo, life)

	res, err := uc.Execute(context.Background(), teardownenvironment.Command{
		EnvironmentID: "env-1", Reboot: true, CreatedBy: "acct-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(life.tornDown) != 1 {
		t.Fatalf("torn down = %v", life.tornDown)
	}
	if len(life.provisioned) != 1 {
		t.Fatalf("provisioned = %v", life.provisioned)
	}
	got := life.provisioned[0]
	if got.TicketID != "tkt-1" || got.ProjectID != "prj-1" || got.Branch != "main" || got.CreatedBy != "acct-1" {
		t.Fatalf("provision request = %+v", got)
	}
	if res.ReplacementID != "env-2" || res.Status != string(domainenvironment.StatusBooting) {
		t.Fatalf("res = %+v", res)
	}
}

func TestExecute_RebootDoesNotProvisionWhenTeardownFails(t *testing.T) {
	repo := repoWith(&domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning})
	life := &fakeLifecycle{teardownErr: errors.New("provider down")}
	uc := teardownenvironment.NewUseCase(teardownenvironment.Config{}, repo, life)

	if _, err := uc.Execute(context.Background(), teardownenvironment.Command{EnvironmentID: "env-1", Reboot: true}); err == nil {
		t.Fatal("expected error")
	}
	if len(life.provisioned) != 0 {
		t.Fatalf("must not provision on a failed teardown: %v", life.provisioned)
	}
}

func TestExecute_RequiresATarget(t *testing.T) {
	uc := teardownenvironment.NewUseCase(
		teardownenvironment.Config{}, &testutil.MockEnvironmentRepository{}, &fakeLifecycle{},
	)
	if _, err := uc.Execute(context.Background(), teardownenvironment.Command{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestNewUseCase_PanicsWithoutLifecycle(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	teardownenvironment.NewUseCase(teardownenvironment.Config{}, &testutil.MockEnvironmentRepository{}, nil)
}

func repoWith(row *domainenvironment.Environment) *testutil.MockEnvironmentRepository {
	return &testutil.MockEnvironmentRepository{
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			if row.ID != id {
				return nil, nil
			}
			cp := *row
			return &cp, nil
		},
	}
}

type fakeLifecycle struct {
	tornDown    []string
	provisioned []interfaces.EnvironmentProvisionRequest
	replacement *domainenvironment.Environment
	teardownErr error
}

func (f *fakeLifecycle) Provision(_ context.Context, req interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	f.provisioned = append(f.provisioned, req)
	return f.replacement, nil
}

func (f *fakeLifecycle) ProvisionBooting(ctx context.Context, req interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	return f.Provision(ctx, req)
}

func (f *fakeLifecycle) RequestTeardown(context.Context, interfaces.EnvironmentTeardownRequest) (interfaces.EnvironmentTeardownResult, error) {
	return interfaces.EnvironmentTeardownResult{}, errors.New("worker must not re-enqueue itself")
}

func (f *fakeLifecycle) Teardown(_ context.Context, environmentID string) (interfaces.EnvironmentTeardownResult, error) {
	if f.teardownErr != nil {
		return interfaces.EnvironmentTeardownResult{}, f.teardownErr
	}
	f.tornDown = append(f.tornDown, environmentID)
	return interfaces.EnvironmentTeardownResult{
		EnvironmentID: environmentID,
		Status:        string(domainenvironment.StatusStopped),
	}, nil
}
