package bootstrap

import (
	"context"
	"fmt"

	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/wire"
)

// Bootstrap wires the full dependency graph from a Config.
// workerCtx controls background worker lifetimes (pool, reaper, activity flush).
func Bootstrap(cfg config.Config, workerCtx context.Context) (*dependencies.Dependencies, error) {
	deps := &dependencies.Dependencies{Config: cfg}

	state, err := wire.WireInfra(cfg, deps)
	if err != nil {
		deps.Close()
		return nil, err
	}

	if err := wire.WireVCS(cfg, deps, state); err != nil {
		deps.Close()
		return nil, err
	}
	if err := wire.WireSlack(cfg, deps); err != nil {
		deps.Close()
		return nil, err
	}
	if err := wire.WireWorkers(cfg, deps, state, workerCtx); err != nil {
		deps.Close()
		return nil, err
	}

	if err := composition.SmokeResolve(deps.App); err != nil {
		deps.Close()
		return nil, fmt.Errorf("bootstrap: %w", err)
	}

	return deps, nil
}
