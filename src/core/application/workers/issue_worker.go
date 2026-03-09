package workers

import (
	"context"
	"runtime/debug"
	"sync"

	"naokiagents/core/application/usecases"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

// IssueWorker dequeues jobs and processes them with bounded concurrency.
// It uses a buffered channel as a semaphore to limit goroutines.
type IssueWorker struct {
	jobQueue     ports.JobQueue
	processIssue *usecases.ProcessIssue
	logger       ports.Logger
	concurrency  int

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewIssueWorker(jobQueue ports.JobQueue, processIssue *usecases.ProcessIssue, logger ports.Logger, concurrency int) *IssueWorker {
	return &IssueWorker{
		jobQueue:     jobQueue,
		processIssue: processIssue,
		logger:       logger,
		concurrency:  concurrency,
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
				continue
			}

			w.wg.Add(1)
			go w.processJob(ctx, j, sem)
		}
	}()
}

func (w *IssueWorker) processJob(ctx context.Context, j *job.Job, sem <-chan struct{}) {
	defer w.wg.Done()
	defer func() { <-sem }()
	defer func() {
		if r := recover(); r != nil {
			w.logger.Error("panic in job processing",
				ports.F("job_id", j.ID),
				ports.F("panic", r),
				ports.F("stack", string(debug.Stack())),
			)
		}
	}()

	if err := j.Start(); err != nil {
		w.logger.Error("failed to start job",
			ports.F("job_id", j.ID),
			ports.F("error", err.Error()),
		)
		return
	}

	if err := w.jobQueue.Update(ctx, j); err != nil {
		w.logger.Error("failed to update started job",
			ports.F("job_id", j.ID),
			ports.F("error", err.Error()),
		)
		return
	}

	if err := w.processIssue.Execute(ctx, j); err != nil {
		w.logger.Error("job processing failed",
			ports.F("job_id", j.ID),
			ports.F("error", err.Error()),
		)
	}
}

// Stop gracefully shuts down: stops dequeuing and waits for in-flight jobs.
func (w *IssueWorker) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
	w.wg.Wait()
}
