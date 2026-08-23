package environmentlifecycle

import (
	"context"
	"errors"
	"testing"

	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

func TestTeardown_RemovesContainersAndMarksStopped(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{ID: "env-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning}
	provider := &fakeEnvironmentsProvider{listed: []output.ListedEnvironment{{ID: "ctr-1"}, {ID: "ctr-2"}}}
	broadcast := &fakeBroadcast{}
	svc := NewService(repo, provider, &fakeJobDispatch{}, broadcast, nil, nil)

	res, err := svc.Teardown(context.Background(), "env-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("status = %s", res.Status)
	}
	if len(provider.removed) != 2 {
		t.Fatalf("removed = %v", provider.removed)
	}
	if len(repo.deletedEndpoints) != 1 || repo.deletedEndpoints[0] != "env-1" {
		t.Fatalf("deleted endpoints = %v", repo.deletedEndpoints)
	}
	if len(repo.updated) != 1 || repo.updated[0].Status != domainenvironment.StatusStopped {
		t.Fatalf("updated = %+v", repo.updated)
	}
	if len(broadcast.envelopes) != 1 {
		t.Fatalf("broadcasts = %d", len(broadcast.envelopes))
	}
	if len(provider.execs) == 0 {
		t.Fatal("expected emergency persist ExecContainer before remove")
	}
}

func TestTeardown_MarksStoppedWhenRemoveErrsButNothingRemains(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{ID: "env-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning}
	provider := &fakeEnvironmentsProvider{
		listed:      []output.ListedEnvironment{{ID: "ctr-1"}},
		removeErr:   errors.New("destroy not confirmed yet"),
		reListEmpty: true,
	}
	svc := NewService(repo, provider, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)

	res, err := svc.Teardown(context.Background(), "env-1")
	if err != nil {
		t.Fatalf("teardown must not fail when the provider has nothing left: %v", err)
	}
	if res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("status = %s", res.Status)
	}
	if len(repo.deletedEndpoints) != 1 {
		t.Fatalf("deleted endpoints = %v", repo.deletedEndpoints)
	}
}

func TestTeardown_FailsWhenContainersSurviveRemoveError(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{ID: "env-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning}
	provider := &fakeEnvironmentsProvider{
		listed:    []output.ListedEnvironment{{ID: "ctr-1"}},
		removeErr: errors.New("boom"),
	}
	svc := NewService(repo, provider, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)

	if _, err := svc.Teardown(context.Background(), "env-1"); err == nil {
		t.Fatal("expected error while containers remain")
	}
	if len(repo.updated) != 0 {
		t.Fatalf("row must stay RUNNING: %+v", repo.updated)
	}
}

func TestTeardown_UnknownEnvironmentIsIdempotent(t *testing.T) {
	svc := NewService(newFakeEnvironmentRepository(), &fakeEnvironmentsProvider{}, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)
	res, err := svc.Teardown(context.Background(), "missing")
	if err != nil {
		t.Fatal(err)
	}
	if res.EnvironmentID != "missing" || res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("res = %+v", res)
	}
}

func TestTeardown_RequiresID(t *testing.T) {
	svc := NewService(newFakeEnvironmentRepository(), &fakeEnvironmentsProvider{}, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)
	if _, err := svc.Teardown(context.Background(), ""); err == nil {
		t.Fatal("expected error")
	}
}
