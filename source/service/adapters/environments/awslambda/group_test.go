package awslambda

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

type fakeProvisioner struct {
	mu            sync.Mutex
	projectID     string
	envs          map[string]environmentResponse
	postOrder     []string
	postBatches   int
	deleteSeen    bool
	apiKey        string
	postStatus    int
	execSeen      executionRequest
	destroyStatus string
	destroyError  string
}

func (f *fakeProvisioner) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("x-api-key") != f.apiKey {
		http.Error(w, `{"error":"missing API key"}`, http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if strings.Contains(r.URL.Path, "/executions") {
		f.serveExecution(w, r)
		return
	}

	switch r.Method {
	case http.MethodPost:
		var req createRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t := http.StatusBadRequest
			http.Error(w, `{"error":"bad body"}`, t)
			return
		}
		if f.envs == nil {
			f.envs = make(map[string]environmentResponse)
		}
		f.postBatches++
		for _, env := range req.Environments {
			f.postOrder = append(f.postOrder, env.Name)
			f.envs[env.Name] = environmentResponse{
				Name:     env.Name,
				Host:     env.Name + ".group.internal",
				Ports:    []int{8022},
				Endpoint: env.Name + ".group.internal:8022",
				Status:   "running",
			}
		}
		if f.postStatus != 0 {
			http.Error(w, `{"error":"already accepted"}`, f.postStatus)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"status":"provisioning"}`))
	case http.MethodGet:
		if f.deleteSeen {
			if f.destroyStatus != "" {
				_ = json.NewEncoder(w).Encode(projectResponse{
					ProjectID: f.projectID,
					Status:    f.destroyStatus,
					Error:     f.destroyError,
				})
				return
			}
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		envs := make([]environmentResponse, 0, len(f.envs))
		for _, env := range f.envs {
			envs = append(envs, env)
		}
		_ = json.NewEncoder(w).Encode(projectResponse{
			ProjectID:    f.projectID,
			Status:       "running",
			Environments: envs,
		})
	case http.MethodDelete:
		f.deleteSeen = true
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"status":"destroying"}`))
	default:
		http.Error(w, `{"error":"method"}`, http.StatusMethodNotAllowed)
	}
}

func (f *fakeProvisioner) serveExecution(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		if err := json.NewDecoder(r.Body).Decode(&f.execSeen); err != nil {
			http.Error(w, `{"error":"bad body"}`, http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"executionId":"exec-1","status":"queued"}`))
	case http.MethodGet:
		_, _ = w.Write([]byte(
			`{"executionId":"exec-1","status":"succeeded",` +
				`"exitCode":7,"stdout":"hello","stderr":"problem"}`,
		))
	case http.MethodDelete:
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"executionId":"exec-1","status":"cancelled"}`))
	default:
		http.Error(w, `{"error":"method"}`, http.StatusMethodNotAllowed)
	}
}

func TestGroupBootsIncrementallyAndDisconnects(t *testing.T) {
	fake := &fakeProvisioner{
		projectID: "group-1",
		apiKey:    "secret",
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	provider, err := NewProvider(Config{
		BaseURL:          server.URL,
		APIKey:           "secret",
		PollInterval:     time.Millisecond,
		ProvisionTimeout: time.Second,
		DeleteTimeout:    time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	group := provider.NewGroup()

	for _, key := range []string{"api", "web"} {
		env, err := group.Boot(context.Background(), key, output.EnvironmentConfig{
			Image:       "hash@orgid",
			NetworkMode: output.NetworkBridge,
			JobID:       "group-1",
		})
		if err != nil {
			t.Fatalf("boot %s: %v", key, err)
		}
		if env.Status() != output.EnvironmentActive {
			t.Fatalf("%s status = %s", key, env.Status())
		}
	}

	if err := group.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if err := group.Disconnect(); err != nil {
		t.Fatalf("second disconnect: %v", err)
	}

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if got := fake.postOrder; len(got) != 2 || got[0] != "api" || got[1] != "web" {
		t.Fatalf("post order = %v", got)
	}
	if !fake.deleteSeen {
		t.Fatal("DELETE was not called")
	}
}

func TestGroupCoalescesConcurrentBootsIntoOnePost(t *testing.T) {
	fake := &fakeProvisioner{projectID: "group-1"}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{
		BaseURL:          server.URL,
		PollInterval:     time.Millisecond,
		ProvisionTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	group := provider.NewGroup()

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, key := range []string{"api", "web"} {
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			_, err := group.Boot(context.Background(), k, output.EnvironmentConfig{
				Image:       "tag",
				NetworkMode: output.NetworkBridge,
				JobID:       "group-1",
			})
			errs <- err
		}(key)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.postBatches != 1 {
		t.Fatalf("post batches = %d, want 1; order=%v", fake.postBatches, fake.postOrder)
	}
	if len(fake.postOrder) != 2 {
		t.Fatalf("post order = %v", fake.postOrder)
	}
}

func TestGroupRecoversAcceptedConflict(t *testing.T) {
	fake := &fakeProvisioner{postStatus: http.StatusConflict}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{
		BaseURL:          server.URL,
		PollInterval:     time.Millisecond,
		ProvisionTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	group := provider.NewGroup()
	if _, err := group.Boot(context.Background(), "api", output.EnvironmentConfig{
		Image:       "tag",
		NetworkMode: output.NetworkBridge,
		JobID:       "group-1",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestEnvironmentExecUsesBrokerAndReturnsNonzeroResult(t *testing.T) {
	fake := &fakeProvisioner{}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{
		BaseURL:          server.URL,
		PollInterval:     time.Millisecond,
		ProvisionTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	env, err := provider.NewGroup().Boot(
		context.Background(),
		"api",
		output.EnvironmentConfig{
			Image:       "tag",
			NetworkMode: output.NetworkBridge,
			JobID:       "group-1",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	result, err := env.Exec(
		context.Background(),
		[]string{"sh", "-c", "printf hello; exit 7"},
		"/workspace",
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 7 || result.Stdout != "hello" || result.Stderr != "problem" {
		t.Fatalf("result = %+v", result)
	}

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.execSeen.WorkingDir != "/workspace" {
		t.Fatalf("workingDir = %q", fake.execSeen.WorkingDir)
	}
	if got := fake.execSeen.Command; len(got) != 3 || got[0] != "sh" {
		t.Fatalf("command = %v", got)
	}
}

func TestProviderExecContainerUsesStableEnvironmentID(t *testing.T) {
	fake := &fakeProvisioner{}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{
		BaseURL:      server.URL,
		PollInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := provider.ExecContainer(
		context.Background(),
		"group-1:api",
		[]string{"printf", "hello"},
		"/workspace",
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 7 || result.Stdout != "hello" {
		t.Fatalf("result = %+v", result)
	}
}

func TestProviderContainerReachableAddrUsesCloudMapDNS(t *testing.T) {
	// No HTTP round-trip: host is derived from the container id convention.
	provider, err := NewProvider(Config{BaseURL: "http://127.0.0.1:9"})
	if err != nil {
		t.Fatal(err)
	}

	addr, err := provider.ContainerReachableAddr(
		context.Background(),
		"group-1:api",
		"group-1",
		3000,
	)
	if err != nil {
		t.Fatal(err)
	}
	if addr != "api.group-1.internal:3000" {
		t.Fatalf("addr = %q", addr)
	}
	if _, err := provider.ContainerReachableAddr(context.Background(), "bad", "", 80); err == nil {
		t.Fatal("expected invalid id error")
	}
	if _, err := provider.ContainerReachableAddr(context.Background(), "group-1:api", "", 0); err == nil {
		t.Fatal("expected invalid port error")
	}
}

func TestProviderRemoveDestroysProjectAndWaitsForNotFound(t *testing.T) {
	fake := &fakeProvisioner{}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{
		BaseURL:       server.URL,
		PollInterval:  time.Millisecond,
		DeleteTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := provider.Remove(context.Background(), "environment-1"); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if !fake.deleteSeen {
		t.Fatal("DELETE was not called")
	}
}

func TestProviderRemoveFailsFastOnDestroyFailed(t *testing.T) {
	fake := &fakeProvisioner{
		projectID:     "group-1",
		destroyStatus: "destroy_failed",
		destroyError:  "sg stuck",
	}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{
		BaseURL:       server.URL,
		PollInterval:  time.Millisecond,
		DeleteTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	err = provider.Remove(context.Background(), "group-1")
	if err == nil {
		t.Fatal("expected destroy_failed error")
	}
	if !strings.Contains(err.Error(), "sg stuck") {
		t.Fatalf("error = %v", err)
	}
}

func TestProviderRemoveTreatsUnconfirmedDestroyAsDone(t *testing.T) {
	// The provisioner accepted DELETE but never reaches 404 within the budget.
	// Surfacing that as an error stranded the environment row as RUNNING while
	// AWS was already torn down.
	fake := &fakeProvisioner{projectID: "group-1", destroyStatus: "destroying"}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{
		BaseURL:       server.URL,
		PollInterval:  time.Millisecond,
		DeleteTimeout: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := provider.Remove(context.Background(), "group-1"); err != nil {
		t.Fatalf("unconfirmed destroy must not fail teardown: %v", err)
	}
}

func TestProviderRemovePropagatesCallerCancellation(t *testing.T) {
	fake := &fakeProvisioner{projectID: "group-1", destroyStatus: "destroying"}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{
		BaseURL:       server.URL,
		PollInterval:  time.Millisecond,
		DeleteTimeout: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := provider.Remove(ctx, "group-1"); err == nil {
		t.Fatal("expected cancelled caller context to propagate")
	}
}

func TestProviderListReturnsStableEnvironmentIDs(t *testing.T) {
	fake := &fakeProvisioner{
		projectID: "environment-1",
		envs: map[string]environmentResponse{
			"api": {Name: "api", Status: "running"},
			"old": {Name: "old", Status: "failed"},
		},
	}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	rows, err := provider.List(context.Background(), map[string]string{
		"naoki.environment_id": "environment-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != "environment-1:api" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestProviderListPhaseSelectorDefersToPlatformTTLCleanup(t *testing.T) {
	provider, err := NewProvider(Config{BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}

	rows, err := provider.List(context.Background(), map[string]string{
		"naoki.phase": "execution",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("rows = %+v", rows)
	}
	if err := provider.PruneOrphanJobNetworks(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestGroupRejectsMismatchedJobID(t *testing.T) {
	fake := &fakeProvisioner{}
	server := httptest.NewServer(fake)
	defer server.Close()
	provider, err := NewProvider(Config{
		BaseURL:          server.URL,
		PollInterval:     time.Millisecond,
		ProvisionTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	group := provider.NewGroup()
	if _, err := group.Boot(context.Background(), "api", output.EnvironmentConfig{
		Image:       "tag",
		NetworkMode: output.NetworkBridge,
		JobID:       "group-1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := group.Boot(context.Background(), "web", output.EnvironmentConfig{
		Image:       "tag",
		NetworkMode: output.NetworkBridge,
		JobID:       "group-2",
	}); err == nil {
		t.Fatal("expected mismatched JobID error")
	}
}

func TestProvisionerImage(t *testing.T) {
	tests := map[string]string{
		"hash@orgid":                     "hash-orgid",
		"existing-tag":                   "existing-tag",
		"repo/image@sha256:0123456789ab": "repo/image@sha256:0123456789ab",
	}
	for input, want := range tests {
		if got := provisionerImage(input); got != want {
			t.Errorf("provisionerImage(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestEnvironmentRequestKeepsExecOnlyImageRunning(t *testing.T) {
	request := environmentRequestFromConfig(
		"workspace",
		output.EnvironmentConfig{Image: "sha256:test"},
		8022,
	)
	if got := request.Command; len(got) != 3 ||
		!strings.Contains(got[2], "tail -f /dev/null") {
		t.Fatalf("command = %v", got)
	}
	if len(request.Ports) != 1 || request.Ports[0].Port != 8022 {
		t.Fatalf("ports = %+v", request.Ports)
	}
}

func TestEnvironmentRequestMapsPorts(t *testing.T) {
	request := environmentRequestFromConfig(
		"api",
		output.EnvironmentConfig{
			Image: "tag",
			Ports: []output.PortMapping{
				{EnvironmentPort: 8080},
				{EnvironmentPort: 9090, Protocol: "udp"},
			},
		},
		8022,
	)
	if len(request.Ports) != 2 {
		t.Fatalf("ports = %+v", request.Ports)
	}
	if request.Ports[0].Port != 8080 || request.Ports[0].Protocol != "" {
		t.Fatalf("ports[0] = %+v", request.Ports[0])
	}
	if request.Ports[1].Port != 9090 || request.Ports[1].Protocol != "udp" {
		t.Fatalf("ports[1] = %+v", request.Ports[1])
	}
}

func TestFargateResources(t *testing.T) {
	cpu, memory := fargateResources(output.ResourceLimits{
		CPUCores:    1,
		MemoryBytes: 1024 * 1024 * 1024,
	})
	if cpu != 1024 || memory != 2048 {
		t.Fatalf("resources = (%d, %d), want (1024, 2048)", cpu, memory)
	}
}
