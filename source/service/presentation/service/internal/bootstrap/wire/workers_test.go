package wire

import (
	"context"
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

	WireWorkers(deps.Config, deps, s, context.Background())

	if deps.Infra.WorkerPool == nil {
		t.Fatal("expected worker pool")
	}
	if deps.Services.TicketMove == nil {
		t.Fatal("expected TicketMove service")
	}
	if deps.UseCases.UpdateTicket == nil {
		t.Fatal("expected UpdateTicket use case")
	}
}
