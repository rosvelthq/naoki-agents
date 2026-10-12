package bootstrap

import (
	"context"
	"fmt"

	appvarsrepo "naokiagents/service/adapters/repositories/appvarsrepository/postgresql"
	llmusagerepo "naokiagents/service/adapters/repositories/llmusagerepository/postgresql"
	appvarsreloadsvc "naokiagents/service/core/application/services/configuration/appvarsreload"
	recalculateusage "naokiagents/service/core/application/usecases/orchestrator/capabilities/llmusage/recalculate"
	domainappvars "naokiagents/service/core/domain/appvars"
	"naokiagents/service/infrastructure/postgresql"
	runtimeappvars "naokiagents/service/presentation/service/internal/bootstrap/appvars"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/database"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/env"
	"naokiagents/service/presentation/service/internal/bootstrap/wire"
)

// Bootstrap wires the full dependency graph from a Config.
// workerCtx controls background worker lifetimes (pool, reaper, activity flush).
func Bootstrap(cfg config.Config, workerCtx context.Context) (*dependencies.Dependencies, error) {
	deps := &dependencies.Dependencies{Config: cfg}
	db, err := database.Open(cfg.Application.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database for appvars: %w", err)
	}
	if err := db.PingContext(workerCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database for appvars: %w", err)
	}
	deps.DB = db

	runtimeRegistry := domainappvars.NewRegistry()
	env.SetRegistry(runtimeRegistry)
	appvarsService := appvarsreloadsvc.NewService(appvarsrepo.New(db), runtimeRegistry)
	deps.Services.AppvarsReload = appvarsService
	if err := appvarsService.Reload(workerCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("boot appvars: %w", err)
	}
	// Boot configuration sees the freshly published overlay. Runtime LLM
	// variables continue to refresh through the registry below.
	cfg, err = config.Load()
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("reload config after appvars: %w", err)
	}
	deps.Config = cfg
	deps.Infra.LLMPricing = runtimeRegistry
	deps.Infra.LLMModels = runtimeRegistry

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

	go composition.SeedPlatformNotes(workerCtx, deps.App, deps.Infra.Logger)

	reload := func(ctx context.Context) error {
		if err := appvarsService.Reload(ctx); err != nil {
			return err
		}
		deps.Infra.LLMRegistry.ReloadFromEnv()
		return nil
	}
	go runtimeappvars.RunHourly(workerCtx, reload)
	deps.UseCases.RecalculateLLMUsage = recalculateusage.NewUseCase(
		llmusagerepo.NewRepository(postgresql.New(db)),
		runtimeRegistry,
	)

	return deps, nil
}
