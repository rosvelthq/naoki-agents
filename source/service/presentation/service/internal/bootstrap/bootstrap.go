package bootstrap

import (
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/wire"
)

// Bootstrap wires the full dependency graph from a Config.
func Bootstrap(cfg config.Config) (*dependencies.Dependencies, error) {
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
	wire.WireWorkers(cfg, deps, state)

	return deps, nil
}
