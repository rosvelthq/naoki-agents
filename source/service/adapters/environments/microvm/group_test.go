package microvm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/service/core/ports/output/pod"
	ecosystemwire "naokiagents/services/ecosystem"
)

func testBootConfig(jobID, image string) pod.Spec {
	return pod.Spec{
		Image:       image,
		NetMode:     pod.NetBridge,
		EcosystemID: pod.EcosystemID(jobID),
	}
}

func TestBootCoalescesConcurrentCreates(t *testing.T) {
	t.Parallel()

	var createCount atomic.Int32
	var mu sync.Mutex
	var lastCreate ecosystemwire.WireProvisionRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/environments"):
			createCount.Add(1)
			var req ecosystemwire.WireProvisionRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode create: %v", err)
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			lastCreate = req
			mu.Unlock()

			envs := make([]ecosystemwire.WireUnit, 0, len(req.Units))
			for _, item := range req.Units {
				envs = append(envs, ecosystemwire.WireUnit{
					Name:           item.Name,
					Host:           "10.57.1.2",
					ContainerPorts: []int{8080},
					PublishedHost:  "127.0.0.1",
					PublishedPorts: []int{18001},
					Status:         "running",
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(ecosystemwire.WireEcosystem{
				ID:        "job-1",
				Namespace: "job-1.naoki.local",
				Status:    "running",
				Units:     envs,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	provider, err := NewProvider(Config{
		NodeURL:          srv.URL,
		ProvisionTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	group := provider.NewEcosystem("")

	ctx := context.Background()
	cfg := testBootConfig("job-1", "example/web:latest")
	errCh := make(chan error, 2)
	go func() {
		_, err := group.Boot(ctx, "api", cfg)
		errCh <- err
	}()
	go func() {
		_, err := group.Boot(ctx, "web", cfg)
		errCh <- err
	}()
	for range 2 {
		if err := <-errCh; err != nil {
			t.Fatalf("boot: %v", err)
		}
	}

	if got := createCount.Load(); got != 1 {
		t.Fatalf("create calls=%d want 1", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(lastCreate.Units) != 2 {
		t.Fatalf("coalesced environments=%d want 2", len(lastCreate.Units))
	}
}

func TestDisconnectDestroysProject(t *testing.T) {
	t.Parallel()

	var destroyCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/environments"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(ecosystemwire.WireEcosystem{
				ID:     "job-2",
				Status: "running",
				Units: []ecosystemwire.WireUnit{{
					Name:   "api",
					Host:   "10.57.1.2",
					Status: "running",
				}},
			})
		case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/environments"):
			destroyCount.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/environments"):
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	provider, err := NewProvider(Config{
		NodeURL:       srv.URL,
		DeleteTimeout: 2 * time.Second,
		PollInterval:  10 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	group := provider.NewEcosystem("")

	if _, err := group.Boot(context.Background(), "api", testBootConfig("job-2", "example/api:latest")); err != nil {
		t.Fatal(err)
	}
	if err := group.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if got := destroyCount.Load(); got != 1 {
		t.Fatalf("destroy calls=%d want 1", got)
	}
}
