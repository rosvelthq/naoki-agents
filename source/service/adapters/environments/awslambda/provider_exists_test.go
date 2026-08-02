package awslambda

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEnvironmentExistsUsesProvisionerControlPlane(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/projects/live/environments":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"projectId":"live","status":"running","environments":[]}`))
		case "/projects/gone/environments":
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		default:
			http.Error(w, `{"error":"unexpected"}`, http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	provider, err := NewProvider(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	exists, err := provider.EnvironmentExists(context.Background(), "live")
	if err != nil || !exists {
		t.Fatalf("live exists=%v err=%v", exists, err)
	}
	exists, err = provider.EnvironmentExists(context.Background(), "gone")
	if err != nil || exists {
		t.Fatalf("gone exists=%v err=%v", exists, err)
	}
	if len(paths) != 2 {
		t.Fatalf("requests = %v", paths)
	}
}

func TestEnvironmentExistsDoesNotTreatProviderFailureAsGone(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"unavailable"}`, http.StatusServiceUnavailable)
	}))
	defer server.Close()

	provider, err := NewProvider(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if exists, err := provider.EnvironmentExists(context.Background(), "env-1"); err == nil || exists {
		t.Fatalf("exists=%v err=%v", exists, err)
	}
}

