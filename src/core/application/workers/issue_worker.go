package workers

import (
	"context"
	"fmt"
	"sync"
	"time"

	"naokiagents/core/application/usecases"
	"naokiagents/core/ports"
)

// IssueWorker dequeues jobs and processes them with bounded concurrency.
type IssueWorker struct {
	queue        ports.JobQueue
	processIssue *usecases.ProcessIssue
	logger       ports.Logger
	concurrency  int
	sem          chan struct{}
	wg           sync.WaitGroup
	cancel       context.CancelFunc
}

// NewIssueWorker creates a new IssueWorker.
func NewIssueWorker(
	queue ports.JobQueue,
	processIssue *usecases.ProcessIssue,
	logger ports.Logger,
	concurrency int,
) *IssueWorker {
	return &IssueWorker{
		queue:        queue,
		processIssue: processIssue,
		logger:       logger,
		concurrency:  concurrency,
		sem:          make(chan struct{}, concurrency),
	}
}

// Start begins the worker loop. It blocks until the context is cancelled.
func (w *IssueWorker) Start(ctx context.Context) error {
	ctx, w.cancel = context.WithCancel(ctx)

	for {
		select {
		case <-ctx.Done():
			w.wg.Wait()
			return nil
		case w.sem <- struct{}{}:
			// Acquired semaphore slot
		}

		j, err := w.queue.Dequeue(ctx)
		if err != nil {
			<-w.sem // release semaphore
			if ctx.Err() != nil {
				w.wg.Wait()
				return nil
			}
			w.logger.Error("failed to dequeue job", ports.F("error", err.Error()))
			continue
		}

		if j == nil {
			<-w.sem // release semaphore, no job available
			time.Sleep(100 * time.Millisecond)
			continue
		}

		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			defer func() { <-w.sem }()
			defer func() {
				if r := recover(); r != nil {
					w.logger.Error("panic in job processing",
						ports.F("job_id", j.ID),
						ports.F("panic", fmt.Sprintf("%v", r)))
				}
			}()

			if err := w.processIssue.Execute(ctx, j); err != nil {
				w.logger.Error("job processing failed",
					ports.F("job_id", j.ID),
					ports.F("error", err.Error()))
			}
		}()
	}
}

// Stop gracefully shuts down the worker: stops dequeuing and waits for in-flight jobs.
func (w *IssueWorker) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
	w.wg.Wait()
}
