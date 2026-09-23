package environmentlifecycle

import (
	"context"
	"errors"
	"strings"
	"testing"

	domainenvironment "naokiagents/service/core/domain/environment"
)

func runningEnv(repo *fakeEnvironmentRepository, eps ...domainenvironment.Endpoint) {
	repo.rows["env-1"] = &domainenvironment.Environment{
		ID: "env-1", TicketID: "tkt-1", Status: domainenvironment.StatusRunning,
	}
	repo.endpoints["env-1"] = eps
}

func TestTeardown_DestroysTheEcosystemAndMarksStopped(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	runningEnv(repo,
		domainenvironment.Endpoint{ContainerRef: "ctr-1", HostPort: 3000},
		domainenvironment.Endpoint{ContainerRef: "ctr-2", HostPort: 5432},
	)
	provider := &fakeEcosystems{}
	broadcast := &fakeBroadcast{}
	svc := NewService(repo, provider, &fakeJobDispatch{}, broadcast, nil, nil)

	res, err := svc.Teardown(context.Background(), "env-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("status = %s", res.Status)
	}
	// One Destroy for the whole ecosystem, addressed by the environment id — not one
	// removal per unit. The ref is what provisioning stored, so it must be the row id
	// verbatim or teardown addresses an ecosystem nobody created.
	if len(provider.destroyed) != 1 || provider.destroyed[0] != "env-1" {
		t.Fatalf("destroyed = %v", provider.destroyed)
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
	// Emergency persist runs before the ecosystem goes away: afterwards there is no
	// unit left to exec in, so the work it was saving is gone.
	if len(provider.execs) == 0 {
		t.Fatal("expected emergency persist inside the units before destroy")
	}
	if provider.order[0] != "exec" || provider.order[len(provider.order)-1] != "destroy" {
		t.Fatalf("persist must bracket before destroy: %v", provider.order)
	}
}

func TestTeardown_PersistsEachUnitOnceAcrossSharedEndpoints(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	// One container publishing two ports is two endpoint rows. Persisting twice in the
	// same workspace means a second force-push of a tree that is already pushed.
	runningEnv(repo,
		domainenvironment.Endpoint{ContainerRef: "ctr-1", HostPort: 3000},
		domainenvironment.Endpoint{ContainerRef: "ctr-1", HostPort: 3001},
		domainenvironment.Endpoint{ContainerRef: "ctr-2", HostPort: 5432},
		domainenvironment.Endpoint{ContainerRef: "   "},
		domainenvironment.Endpoint{ContainerRef: ""},
	)
	provider := &fakeEcosystems{}
	svc := NewService(repo, provider, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)

	if _, err := svc.Teardown(context.Background(), "env-1"); err != nil {
		t.Fatal(err)
	}
	units := map[string]int{}
	for _, e := range provider.execs {
		units[strings.SplitN(e, ":", 2)[0]]++
	}
	if len(units) != 2 || units["ctr-1"] == 0 || units["ctr-2"] == 0 {
		t.Fatalf("units touched = %v (execs %v)", units, provider.execs)
	}
	if units["ctr-1"] != units["ctr-2"] {
		t.Fatalf("a shared unit got more work than a single one: %v", units)
	}
}

func TestTeardown_FailsAndKeepsTheRowWhenDestroyFails(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	runningEnv(repo, domainenvironment.Endpoint{ContainerRef: "ctr-1"})
	// A unit that is already gone is Destroy's business to treat as done — that is what
	// the old containersGone re-list compensated for from the outside. An error that
	// reaches here is a real failure, and marking the row STOPPED on it would strand
	// infrastructure nobody is accounting for any more.
	provider := &fakeEcosystems{destroyErr: errors.New("boom")}
	svc := NewService(repo, provider, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)

	if _, err := svc.Teardown(context.Background(), "env-1"); err == nil {
		t.Fatal("expected the destroy failure to surface")
	}
	if len(repo.updated) != 0 {
		t.Fatalf("row must stay RUNNING: %+v", repo.updated)
	}
	if len(repo.deletedEndpoints) != 0 {
		t.Fatalf("endpoints are the only record of the units; they must survive: %v", repo.deletedEndpoints)
	}
}

func TestTeardown_UnreadableEndpointsStillTearDown(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	runningEnv(repo, domainenvironment.Endpoint{ContainerRef: "ctr-1"})
	repo.endpointsErr = errors.New("db down")
	provider := &fakeEcosystems{}
	svc := NewService(repo, provider, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)

	res, err := svc.Teardown(context.Background(), "env-1")
	if err != nil {
		t.Fatalf("persisting is best effort; teardown must not depend on it: %v", err)
	}
	if res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("status = %s", res.Status)
	}
	if len(provider.execs) != 0 {
		t.Fatalf("no unit is known, so nothing can be persisted: %v", provider.execs)
	}
	if len(provider.destroyed) != 1 {
		t.Fatalf("destroyed = %v", provider.destroyed)
	}
}

func TestTeardown_PersistFailureDoesNotBlockDestroy(t *testing.T) {
	repo := newFakeEnvironmentRepository()
	runningEnv(repo, domainenvironment.Endpoint{ContainerRef: "ctr-1"})
	provider := &fakeEcosystems{execErr: errors.New("unit not reachable")}
	svc := NewService(repo, provider, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)

	res, err := svc.Teardown(context.Background(), "env-1")
	if err != nil {
		t.Fatalf("a dead unit must not keep the environment alive: %v", err)
	}
	if res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("status = %s", res.Status)
	}
	if len(provider.destroyed) != 1 {
		t.Fatalf("destroyed = %v", provider.destroyed)
	}
}

func TestTeardown_UnknownEnvironmentIsIdempotent(t *testing.T) {
	provider := &fakeEcosystems{}
	svc := NewService(newFakeEnvironmentRepository(), provider, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)
	res, err := svc.Teardown(context.Background(), "missing")
	if err != nil {
		t.Fatal(err)
	}
	if res.EnvironmentID != "missing" || res.Status != string(domainenvironment.StatusStopped) {
		t.Fatalf("res = %+v", res)
	}
	// Nothing was ever provisioned under that id; asking a driver to destroy it is a
	// round trip that can only fail or lie.
	if len(provider.destroyed) != 0 {
		t.Fatalf("destroyed = %v", provider.destroyed)
	}
}

func TestTeardown_RequiresID(t *testing.T) {
	svc := NewService(newFakeEnvironmentRepository(), &fakeEcosystems{}, &fakeJobDispatch{}, &fakeBroadcast{}, nil, nil)
	if _, err := svc.Teardown(context.Background(), ""); err == nil {
		t.Fatal("expected error")
	}
}
