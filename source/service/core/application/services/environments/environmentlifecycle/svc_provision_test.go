package environmentlifecycle

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	domainenvironment "naokiagents/service/core/domain/environment"
)

func provisionRequest() interfaces.EnvironmentProvisionRequest {
	return interfaces.EnvironmentProvisionRequest{
		OrganizationID: "org-1",
		ProjectID:      "prj-1",
		TicketID:       "tkt-1",
		RepositoryID:   "repo-1",
		Branch:         "main",
		ImageDigest:    "sha256:abc",
		CreatedBy:      "acct-1",
	}
}

func TestProvisionBooting_InsertsWithoutEnqueue(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	dispatch := &fakeJobDispatch{}
	broadcast := &fakeBroadcast{}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, dispatch, broadcast, nil, nil)

	row, err := svc.ProvisionBooting(context.Background(), provisionRequest())
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != domainenvironment.StatusBooting {
		t.Fatalf("status = %s", row.Status)
	}
	if len(dispatch.requests) != 0 {
		t.Fatalf("enqueued = %d, want 0", len(dispatch.requests))
	}
	if len(broadcast.envelopes) != 1 {
		t.Fatalf("broadcasts = %d", len(broadcast.envelopes))
	}
}

func TestProvision_InsertsBootingRowAndEnqueuesBoot(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	dispatch := &fakeJobDispatch{}
	broadcast := &fakeBroadcast{}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, dispatch, broadcast, nil, nil)

	row, err := svc.Provision(context.Background(), provisionRequest())
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != domainenvironment.StatusBooting {
		t.Fatalf("status = %s", row.Status)
	}
	if row.ExpiresAt == nil {
		t.Fatal("expected default TTL to set expiry")
	}
	if len(dispatch.requests) != 1 {
		t.Fatalf("enqueued = %d", len(dispatch.requests))
	}
	if len(broadcast.envelopes) != 1 {
		t.Fatalf("broadcasts = %d", len(broadcast.envelopes))
	}
}

func TestProvision_RejectsSecondActiveEnvironment(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	repo.active = &domainenvironment.Environment{ID: "env-0", TicketID: "tkt-1"}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)

	_, err := svc.Provision(context.Background(), provisionRequest())
	if err == nil || !strings.Contains(err.Error(), "already active") {
		t.Fatalf("err = %v", err)
	}
	if len(repo.inserted) != 0 {
		t.Fatal("expected no insert")
	}
}

func TestProvision_EnqueueFailureMarksRowError(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	dispatch := &fakeJobDispatch{enqueueErr: errors.New("queue down")}
	broadcast := &fakeBroadcast{}
	svc := NewService(repo, &fakeEnvironmentsProvider{}, dispatch, broadcast, nil, nil)

	_, err := svc.Provision(context.Background(), provisionRequest())
	if err == nil || !strings.Contains(err.Error(), "enqueue environment boot") {
		t.Fatalf("err = %v", err)
	}
	if len(repo.updated) != 1 || repo.updated[0].Status != domainenvironment.StatusError {
		t.Fatalf("updated = %+v", repo.updated)
	}
	// BOOTING from ProvisionBooting, then ERROR after enqueue failure.
	if len(broadcast.envelopes) != 2 {
		t.Fatalf("broadcasts = %d", len(broadcast.envelopes))
	}
}

func TestProvision_WithoutDispatchFailsExplicitly(t *testing.T) {
	svc := NewService(newFakeEnvironmentRepository(), &fakeEnvironmentsProvider{}, nil, &fakeBroadcast{}, nil, nil)
	_, err := svc.Provision(context.Background(), provisionRequest())
	if err == nil || !strings.Contains(err.Error(), "job dispatch not configured") {
		t.Fatalf("err = %v", err)
	}
}
