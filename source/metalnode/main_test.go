package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleCreateAddsToExistingProject(t *testing.T) {
	p := &project{
		jobID:       "job-1",
		vms:         map[string]*vm{"api": {name: "api", podIP: "10.57.1.2"}},
		subnetOctet: 1,
		bridge:      "br-test",
	}
	s := &server{
		projects:    map[string]*project{"job-1": p},
		imageBuilds: make(map[string]*pendingImageBuild),
		bootEnvironment: func(_ context.Context, p *project, env envReq) (envResp, error) {
			v := &vm{name: env.Name, podIP: "10.57.1.3", containerPorts: []int{8080}}
			p.mu.Lock()
			p.vms[env.Name] = v
			p.mu.Unlock()
			return vmEnvResp(env.Name, v), nil
		},
		refreshNetwork:     func(context.Context, *project) error { return nil },
		configureHostFiles: func(context.Context, *project) {},
	}
	t.Cleanup(func() { _ = s.destroyProject(context.Background(), "job-1") })

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/projects/{projectId}/environments", s.handleCreate)
	req := httptest.NewRequest(http.MethodPost, "/v1/projects/job-1/environments", strings.NewReader(
		`{"environments":[{"name":"web","image":"example/web:latest","ports":[{"port":8080}]}]}`,
	))
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.vms["api"] == nil || p.vms["web"] == nil {
		t.Fatalf("incremental create replaced environments: %#v", p.vms)
	}
}

func TestAllocateSubnetOctetProbesPastActiveCollision(t *testing.T) {
	projectID := "new-job"
	preferred := jobSubnetOctet(projectID)
	s := &server{projects: map[string]*project{
		"active-job": {subnetOctet: preferred},
	}}

	got, err := s.allocateSubnetOctetLocked(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if got == preferred {
		t.Fatalf("allocated active subnet octet %d", got)
	}
}

func TestExpireProjectHonorsTTLGeneration(t *testing.T) {
	p := &project{jobID: "job-1", vms: make(map[string]*vm), ttlGeneration: 2}
	s := &server{projects: map[string]*project{"job-1": p}}

	if err := s.expireProject("job-1", p, 1); err != nil {
		t.Fatal(err)
	}
	if s.projects["job-1"] == nil {
		t.Fatal("stale TTL generation destroyed the project")
	}
	if err := s.expireProject("job-1", p, 2); err != nil {
		t.Fatal(err)
	}
	if s.projects["job-1"] != nil {
		t.Fatal("current TTL generation did not destroy the project")
	}
}
