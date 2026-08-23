package environmentlifecycle

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	environmentteardownenqueue "naokiagents/service/core/application/library/jobenqueue/environmentteardown"
	domainenvironment "naokiagents/service/core/domain/environment"
)

func TestRequestTeardown_EnqueuesWithoutTouchingProvider(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{
		ID: "env-1", OrganizationID: "org-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning,
	}
	provider := &fakeEnvironmentsProvider{}
	dispatch := &fakeJobDispatch{}
	broadcast := &fakeBroadcast{}
	svc := NewService(repo, provider, dispatch, broadcast, nil, nil)

	res, err := svc.RequestTeardown(context.Background(), interfaces.EnvironmentTeardownRequest{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != string(domainenvironment.StatusStopping) {
		t.Fatalf("status = %s", res.Status)
	}
	if len(dispatch.requests) != 1 {
		t.Fatalf("requests = %d", len(dispatch.requests))
	}
	req, ok := dispatch.requests[0].(environmentteardownenqueue.JobRequest)
	if !ok {
		t.Fatalf("request type = %T", dispatch.requests[0])
	}
	if req.EnvironmentID != "env-1" || req.TicketID != "tkt-1" || req.OrgID != "org-1" || req.Reboot {
		t.Fatalf("request = %+v", req)
	}
	// The provider wait belongs to the worker: touching it here reintroduces the
	// request deadline that stranded rows as RUNNING.
	if provider.listCalls != 0 || len(provider.removed) != 0 {
		t.Fatalf("provider touched: list=%d removed=%v", provider.listCalls, provider.removed)
	}
	// Teardown runs for minutes. Without an immediate STOPPING row and broadcast the
	// UI keeps showing a live environment and the destroy looks like it did nothing.
	if len(repo.updated) != 1 || repo.updated[0].Status != domainenvironment.StatusStopping {
		t.Fatalf("updated = %+v", repo.updated)
	}
	if len(broadcast.envelopes) != 1 {
		t.Fatalf("broadcasts = %d", len(broadcast.envelopes))
	}
}

func TestRequestTeardown_AlreadyStoppedDoesNotReviveRow(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{
		ID: "env-1", OrganizationID: "org-1", TicketID: "tkt-1", Status: domainenvironment.StatusStopped,
	}
	dispatch := &fakeJobDispatch{}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, dispatch, &fakeBroadcast{}, nil, nil)

	res, err := svc.RequestTeardown(context.Background(), interfaces.EnvironmentTeardownRequest{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("status = %s", res.Status)
	}
	// STOPPING is non-terminal and holds the ticket's active slot, so moving a
	// stopped row there would block the next environment for nothing.
	if len(repo.updated) != 0 || len(dispatch.requests) != 0 {
		t.Fatalf("updated = %+v requests = %d", repo.updated, len(dispatch.requests))
	}
}

func TestRequestTeardown_RestoresStatusWhenEnqueueFails(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{
		ID: "env-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning,
	}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, &fakeJobDispatch{enqueueErr: errors.New("queue down")}, &fakeBroadcast{}, nil, nil)

	if _, err := svc.RequestTeardown(context.Background(), interfaces.EnvironmentTeardownRequest{
		EnvironmentID: "env-1",
	}); err == nil {
		t.Fatal("expected error")
	}
	// A row left STOPPING with no job behind it never reaches STOPPED on its own.
	if len(repo.updated) != 2 || repo.updated[1].Status != domainenvironment.StatusRunning {
		t.Fatalf("status must roll back to RUNNING: %+v", repo.updated)
	}
}

func TestRequestTeardown_RebootMarksRebootingAndFlagsJob(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{
		ID: "env-1", OrganizationID: "org-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning,
	}
	dispatch := &fakeJobDispatch{}
	broadcast := &fakeBroadcast{}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, dispatch, broadcast, nil, nil)

	res, err := svc.RequestTeardown(context.Background(), interfaces.EnvironmentTeardownRequest{
		EnvironmentID: "env-1", Reboot: true, CreatedBy: "acct-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != string(domainenvironment.StatusRebooting) {
		t.Fatalf("status = %s", res.Status)
	}
	req := dispatch.requests[0].(environmentteardownenqueue.JobRequest)
	if !req.Reboot || req.CreatedBy != "acct-1" {
		t.Fatalf("request = %+v", req)
	}
	if len(repo.updated) != 1 || repo.updated[0].Status != domainenvironment.StatusRebooting {
		t.Fatalf("updated = %+v", repo.updated)
	}
	if len(broadcast.envelopes) != 1 {
		t.Fatalf("broadcasts = %d", len(broadcast.envelopes))
	}
}

func TestRequestTeardown_RebootRestoresStatusWhenEnqueueFails(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{
		ID: "env-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning,
	}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, &fakeJobDispatch{enqueueErr: errors.New("queue down")}, &fakeBroadcast{}, nil, nil)

	if _, err := svc.RequestTeardown(context.Background(), interfaces.EnvironmentTeardownRequest{
		EnvironmentID: "env-1", Reboot: true,
	}); err == nil {
		t.Fatal("expected error")
	}
	if len(repo.updated) != 2 || repo.updated[1].Status != domainenvironment.StatusRunning {
		t.Fatalf("status must roll back to RUNNING: %+v", repo.updated)
	}
}

// Re-requesting the same intent on a row already in the target status must not write the
// status it already has or broadcast a change that did not happen. The enqueue still runs:
// a row can sit in STOPPING behind a job that died terminally, and clicking destroy again
// is the only way out of that.
func TestRequestTeardown_SameIntentDoesNotRebroadcast(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{
		ID: "env-1", OrganizationID: "org-1", TicketID: "tkt-1", Status: domainenvironment.StatusStopping,
	}
	dispatch := &fakeJobDispatch{}
	broadcast := &fakeBroadcast{}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, dispatch, broadcast, nil, nil)

	res, err := svc.RequestTeardown(context.Background(), interfaces.EnvironmentTeardownRequest{EnvironmentID: "env-1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != string(domainenvironment.StatusStopping) {
		t.Fatalf("status = %s", res.Status)
	}
	if len(repo.updated) != 0 || len(broadcast.envelopes) != 0 {
		t.Fatalf("updated = %+v broadcasts = %d", repo.updated, len(broadcast.envelopes))
	}
	if len(dispatch.requests) != 1 {
		t.Fatalf("requests = %d, want the enqueue to still run", len(dispatch.requests))
	}
}

// A hard reboot on a row already STOPPING is a change of intent, not a repeat: the status
// has to move to REBOOTING and the job has to carry Reboot, or the UI reports a destroy
// that is about to reprovision.
func TestRequestTeardown_RebootOverStoppingSwitchesIntent(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.rows["env-1"] = &domainenvironment.Environment{
		ID: "env-1", OrganizationID: "org-1", TicketID: "tkt-1", Status: domainenvironment.StatusStopping,
	}
	dispatch := &fakeJobDispatch{}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, dispatch, &fakeBroadcast{}, nil, nil)

	res, err := svc.RequestTeardown(context.Background(), interfaces.EnvironmentTeardownRequest{
		EnvironmentID: "env-1", Reboot: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != string(domainenvironment.StatusRebooting) {
		t.Fatalf("status = %s", res.Status)
	}
	req := dispatch.requests[0].(environmentteardownenqueue.JobRequest)
	if !req.Reboot {
		t.Fatalf("request = %+v", req)
	}
	// The two intents are separate queue entries — same key would hand back the
	// destroy job already queued and skip the reprovision.
	teardownKey := environmentteardownenqueue.JobRequest{EnvironmentID: "env-1"}.IdempotencyKey()
	if req.IdempotencyKey() == teardownKey {
		t.Fatalf("reboot collapses onto the destroy job: %q", teardownKey)
	}
}

func TestRequestTeardown_UnknownEnvironmentIsIdempotent(t *testing.T) {
	dispatch := &fakeJobDispatch{}
	svc := NewService(newFakeEnvironmentRepository(), &fakeEnvironmentsProvider{}, dispatch, &fakeBroadcast{}, nil, nil)

	res, err := svc.RequestTeardown(context.Background(), interfaces.EnvironmentTeardownRequest{EnvironmentID: "gone"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("status = %s", res.Status)
	}
	if len(dispatch.requests) != 0 {
		t.Fatalf("must not enqueue for an unknown environment: %d", len(dispatch.requests))
	}
}

func TestRequestTeardown_RequiresID(t *testing.T) {
	svc := NewService(newFakeEnvironmentRepository(), &fakeEnvironmentsProvider{}, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)
	if _, err := svc.RequestTeardown(context.Background(), interfaces.EnvironmentTeardownRequest{}); err == nil {
		t.Fatal("expected error")
	}
}
