package workers

import (
	"context"
	"sync"
	"time"

	"naokiagents/core/application/usecases"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// SyncWorker runs SyncIssues on a configurable polling interval.
type SyncWorker struct {
	syncIssues *usecases.SyncIssues
	agentID    string
	interval   time.Duration
	logger     output.Logger

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewSyncWorker(syncIssues *usecases.SyncIssues, agentID string, interval time.Duration, logger output.Logger) *SyncWorker {
	return &SyncWorker{
		syncIssues: syncIssues,
		agentID:    agentID,
		interval:   interval,
		logger:     logger,
	}
}

// Start begins the polling loop in a background goroutine. It is non-blocking;
// errors from the loop are logged internally. Use Stop() for graceful shutdown.
func (w *SyncWorker) Start(ctx context.Context) {
	ctx, w.cancel = context.WithCancel(ctx)

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()

		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()

		// Run once immediately on start
		if err := w.syncIssues.Execute(ctx, w.agentID); err != nil {
			w.logger.Error("sync issues failed", ports.F("error", err.Error()))
		}

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := w.syncIssues.Execute(ctx, w.agentID); err != nil {
					w.logger.Error("sync issues failed", ports.F("error", err.Error()))
				}
			}
		}
	}()
}

func (w *SyncWorker) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
	w.wg.Wait()
}

// SyncWorkerMultiProject runs SyncIssuesMultiProject on a configurable polling interval.
type SyncWorkerMultiProject struct {
	syncIssues *usecases.SyncIssuesMultiProject
	agentID    string
	interval   time.Duration
	logger     output.Logger

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewSyncWorkerMultiProject(syncIssues *usecases.SyncIssuesMultiProject, agentID string, interval time.Duration, logger output.Logger) *SyncWorkerMultiProject {
	return &SyncWorkerMultiProject{
		syncIssues: syncIssues,
		agentID:    agentID,
		interval:   interval,
		logger:     logger,
	}
}

func (w *SyncWorkerMultiProject) Start(ctx context.Context) {
	ctx, w.cancel = context.WithCancel(ctx)

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()

		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()

		// Run once immediately on start
		if err := w.syncIssues.Execute(ctx, w.agentID); err != nil {
			w.logger.Error("sync issues failed", ports.F("error", err.Error()))
		}

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := w.syncIssues.Execute(ctx, w.agentID); err != nil {
					w.logger.Error("sync issues failed", ports.F("error", err.Error()))
				}
			}
		}
	}()
}

func (w *SyncWorkerMultiProject) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
	w.wg.Wait()
}
