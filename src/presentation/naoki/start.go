package main

import (
	"context"
	"os/signal"
	"syscall"

	"naokiagents/core/application/workers"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"

	"naokiagents/adapters/toolprovider/mcpbeta"
	sqliteinfra "naokiagents/infrastructure/sqlite"
)

// SyncWorkerInterface abstracts single and multi-project sync workers.
type SyncWorkerInterface interface {
	Start(ctx context.Context)
	Stop()
}

// App holds all runtime components and manages their lifecycle.
type App struct {
	issueWorker *workers.IssueWorker
	syncWorker  SyncWorkerInterface
	db          *sqliteinfra.DB
	mcpProvider *mcpbeta.Provider // may be nil
	logger      output.Logger
}

// Run starts the application, blocks until a shutdown signal is received,
// then performs graceful shutdown.
func (a *App) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	a.syncWorker.Start(ctx)
	a.issueWorker.Start(ctx)

	a.logger.Info("naoki started, waiting for shutdown signal")
	<-ctx.Done()
	a.logger.Info("shutdown signal received")

	a.logger.Info("stopping issue worker")
	a.issueWorker.Stop()

	a.logger.Info("stopping sync worker")
	a.syncWorker.Stop()

	if a.mcpProvider != nil {
		a.logger.Info("closing MCP provider")
		a.mcpProvider.Close()
	}

	a.logger.Info("closing database")
	if err := a.db.Close(); err != nil {
		a.logger.Error("failed to close database", ports.F("error", err.Error()))
	}

	a.logger.Info("shutdown complete")
	return nil
}
