package wire

import (
	"context"
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

func TestWireWorkers_MinimalConfigDoesNotPanic(t *testing.T) {
	deps := &dependencies.Dependencies{
		Config: config.Config{
			Jobs: config.JobsConfig{Enabled: false},
		},
		App: composition.NewApp(),
	}
	s := &state{}

	if err := WireWorkers(deps.Config, deps, s, context.Background()); err != nil {
		t.Fatal(err)
	}

	if deps.Infra.WorkerPool == nil {
		t.Fatal("expected worker pool")
	}
}
