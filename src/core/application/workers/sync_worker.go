package workers

import (
	"context"
	"time"

	"naokiagents/core/application/usecases"
	"naokiagents/core/ports"
)

// SyncWorker runs SyncIssues on a configurable polling interval.
type SyncWorker struct {
	syncIssues *usecases.SyncIssues
	agentID    string
	interval   time.Duration
	logger     ports.Logger
	cancel     context.CancelFunc
	done       chan struct{}
}

// NewSyncWorker creates a new SyncWorker.
func NewSyncWorker(
	syncIssues *usecases.SyncIssues,
	agentID string,
	interval time.Duration,
	logger ports.Logger,
) *SyncWorker {
	return &SyncWorker{
		syncIssues: syncIssues,
		agentID:    agentID,
		interval:   interval,
		logger:     logger,
		done:       make(chan struct{}),
	}
}

// Start begins the polling loop. It blocks until the context is cancelled.
func (w *SyncWorker) Start(ctx context.Context) error {
	ctx, w.cancel = context.WithCancel(ctx)
	defer close(w.done)

	// Run immediately on start
	if w.syncIssues != nil {
		if err := w.syncIssues.Execute(ctx, w.agentID); err != nil {
			w.logger.Error("sync issues failed", ports.F("error", err.Error()))
		}
	}

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if w.syncIssues != nil {
				if err := w.syncIssues.Execute(ctx, w.agentID); err != nil {
					w.logger.Error("sync issues failed", ports.F("error", err.Error()))
				}
			}
		}
	}
}

// Stop gracefully shuts down the worker.
func (w *SyncWorker) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
	<-w.done
}
