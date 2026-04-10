package workers

import (
	"context"
	"runtime/debug"
	"sync"
	"time"

	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// heartbeatInterval is how often the worker refreshes a job's lock timestamp.
// Must be well under the stale threshold (5 min) to prevent false reclaim.
const heartbeatInterval = 1 * time.Minute

// IssueProcessor is the interface for processing issues (single or multi-project).
type IssueProcessor interface {
	Execute(ctx context.Context, j *job.Job) error
}

// IssueWorker dequeues jobs and processes them with bounded concurrency.
// It uses a buffered channel as a semaphore to limit goroutines.
type IssueWorker struct {
	jobQueue     output.JobQueue
	processIssue IssueProcessor
	logger       output.Logger
	concurrency  int

	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu         sync.Mutex
	jobCancels map[string]context.CancelFunc // jobID → cancel
}

func NewIssueWorker(jobQueue output.JobQueue, processIssue IssueProcessor, logger output.Logger, concurrency int) *IssueWorker {
	return &IssueWorker{
		jobQueue:     jobQueue,
		processIssue: processIssue,
		logger:       logger,
		concurrency:  concurrency,
		jobCancels:   make(map[string]context.CancelFunc),
	}
}

// Start begins the dispatch loop in a background goroutine. It is non-blocking;
// errors from the loop are logged internally. Use Stop() for graceful shutdown.
func (w *IssueWorker) Start(ctx context.Context) {
	ctx, w.cancel = context.WithCancel(ctx)
	sem := make(chan struct{}, w.concurrency)

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()

		for {
			select {
			case <-ctx.Done():
				return
			case sem <- struct{}{}:
			}

			j, err := w.jobQueue.Dequeue(ctx)
			if err != nil {
				<-sem
				if ctx.Err() != nil {
					return
				}
				w.logger.Error("dequeue failed", ports.F("error", err.Error()))
				continue
			}

			if j == nil {
				<-sem
				select {
				case <-ctx.Done():
					return
				case <-time.After(5 * time.Second):
				}
				continue
			}

			// Each job gets its own cancellable context so we can force-kill it on shutdown.
			jobCtx, jobCancel := context.WithCancel(ctx)
			w.mu.Lock()
			w.jobCancels[j.ID] = jobCancel
			w.mu.Unlock()

			w.wg.Add(1)
			go w.processJob(jobCtx, j, jobCancel, sem)
		}
	}()
}

func (w *IssueWorker) processJob(ctx context.Context, j *job.Job, jobCancel context.CancelFunc, sem <-chan struct{}) {
	defer w.wg.Done()
	defer func() { <-sem }()
	defer func() {
		jobCancel()
		w.mu.Lock()
		delete(w.jobCancels, j.ID)
		w.mu.Unlock()
	}()
	defer func() {
		if r := recover(); r != nil {
			w.logger.Error("panic in job processing",
				ports.F("job_id", j.ID),
				ports.F("panic", r),
				ports.F("stack", string(debug.Stack())),
			)
		}
	}()

	// Heartbeat goroutine — keeps the job's lock alive in the DB.
	hbDone := make(chan struct{})
	go func() {
		defer close(hbDone)
		ticker := time.NewTicker(heartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := w.jobQueue.Heartbeat(ctx, j.ID); err != nil {
					w.logger.Warn("heartbeat failed",
						ports.F("job_id", j.ID),
						ports.F("error", err.Error()),
					)
				}
			}
		}
	}()

	if err := w.processIssue.Execute(ctx, j); err != nil {
		w.logger.Error("job processing failed",
			ports.F("job_id", j.ID),
			ports.F("error", err.Error()),
		)
	}

	// Cancel context to stop heartbeat goroutine, then wait for it.
	jobCancel()
	<-hbDone
}

// CancelJob cancels a specific in-flight job by ID. Used when stale reclaim
// detects the job should be stopped.
func (w *IssueWorker) CancelJob(jobID string) {
	w.mu.Lock()
	cancel, ok := w.jobCancels[jobID]
	w.mu.Unlock()
	if ok {
		w.logger.Info("cancelling reclaimed job", ports.F("job_id", jobID))
		cancel()
	}
}

// Stop shuts down the worker: cancels the dispatch loop, force-cancels all
// in-flight jobs, and waits up to 10 seconds for them to finish.
func (w *IssueWorker) Stop() {
	if w.cancel != nil {
		w.cancel()
	}

	// Force-cancel all in-flight jobs immediately.
	w.mu.Lock()
	for id, cancel := range w.jobCancels {
		w.logger.Info("force-cancelling in-flight job", ports.F("job_id", id))
		cancel()
	}
	w.mu.Unlock()

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		w.logger.Info("issue worker stopped")
	case <-time.After(10 * time.Second):
		w.logger.Warn("issue worker shutdown timed out after 10s")
	}
}
