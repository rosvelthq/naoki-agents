package wire

import (
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

func TestWireWorkers_MinimalConfigDoesNotPanic(t *testing.T) {
	deps := &dependencies.Dependencies{
		Config: config.Config{
			Jobs: config.JobsConfig{Enabled: false},
		},
	}
	s := &state{}

	WireWorkers(deps.Config, deps, s)

	if deps.Infra.WorkerPool == nil {
		t.Fatal("expected worker pool")
	}
}
