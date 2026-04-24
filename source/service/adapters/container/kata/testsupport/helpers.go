package testsupport

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"naokiagents/service/adapters/container/kata"
)

// NewTestRuntime connects to containerd using [kata.Config] defaults (including
// NAOKI_CONTAINERD_ADDRESS). The test is skipped when the runtime is unavailable.
func NewTestRuntime(t *testing.T) *kata.Runtime {
	t.Helper()
	ctx := context.Background()
	rt, err := kata.New(ctx, kata.Config{
		Namespace: kata.DefaultNamespace,
		LogsDir:   filepath.Join(t.TempDir(), "kata-it-logs"),
	})
	if err != nil {
		t.Skipf("kata runtime unavailable: %v", err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	return rt
}

// NewWorkdir returns a temporary directory removed when the test finishes.
func NewWorkdir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

// WaitExited blocks until the container's main task has stopped or timeout elapses.
func WaitExited(t *testing.T, rt *kata.Runtime, id string, timeout time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout+2*time.Minute)
	defer cancel()
	if err := rt.WaitExited(ctx, id, timeout); err != nil {
		t.Fatal(err)
	}
}
