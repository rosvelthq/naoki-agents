package workers

import (
	"context"
	"crypto/rand"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// InternalIssueWorker polls the internal tracker for processable issues
// instead of reading from the job queue. It creates a job for each issue
// and delegates to the configured IssueProcessor.
//
// The JobQueue is still used for execution tracking (job = one pipeline run).
type InternalIssueWorker struct {
	internalRepo output.InternalIssueRepository
	jobQueue     output.JobQueue
	projectIDs   []string // projects to poll
	processor    IssueProcessor
	logger       output.Logger
	concurrency  int
	pollInterval time.Duration

	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu         sync.Mutex
	jobCancels map[string]context.CancelFunc
}

func NewInternalIssueWorker(
	internalRepo output.InternalIssueRepository,
	jobQueue output.JobQueue,
	projectIDs []string,
	processor IssueProcessor,
	logger output.Logger,
	concurrency int,
	pollInterval time.Duration,
) *InternalIssueWorker {
	if pollInterval == 0 {
		pollInterval = 10 * time.Second
	}
	return &InternalIssueWorker{
		internalRepo: internalRepo,
		jobQueue:     jobQueue,
		projectIDs:   projectIDs,
		processor:    processor,
		logger:       logger,
		concurrency:  concurrency,
		pollInterval: pollInterval,
		jobCancels:   make(map[string]context.CancelFunc),
	}
}

func (w *InternalIssueWorker) Start(ctx context.Context) {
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

			iss, projectID, found := w.pollNext(ctx)
			if !found {
				<-sem
				select {
				case <-ctx.Done():
					return
				case <-time.After(w.pollInterval):
				}
				continue
			}

			// Check if there's already an active job for this issue.
			existing, _ := w.jobQueue.GetByIssueIDAndProject(ctx, iss.ID, projectID)
			if existing != nil {
				<-sem
				continue
			}

			// Create a job for this issue.
			j, err := w.createJob(ctx, iss, projectID)
			if err != nil {
				<-sem
				w.logger.Error("create job for issue failed",
					ports.F("issue_id", iss.ID),
					ports.F("error", err.Error()),
				)
				continue
			}

			jobCtx, jobCancel := context.WithCancel(ctx)
			w.mu.Lock()
			w.jobCancels[j.ID] = jobCancel
			w.mu.Unlock()

			w.wg.Add(1)
			go w.processJob(jobCtx, j, jobCancel, sem)
		}
	}()
}

// pollNext finds the next processable issue across configured projects.
func (w *InternalIssueWorker) pollNext(ctx context.Context) (issue.Issue, string, bool) {
	status := issue.StatusTodo
	opts := output.ListIssuesOptions{
		Filter: output.IssueFilter{Status: &status},
	}

	bestScore := -1
	var bestIssue issue.Issue
	var bestProject string
	found := false

	for _, pid := range w.projectIDs {
		issues, err := w.internalRepo.ListByProject(ctx, pid, opts)
		if err != nil {
			w.logger.Error("list issues for project",
				ports.F("project_id", pid),
				ports.F("error", err.Error()),
			)
			continue
		}

		now := time.Now()
		for _, iss := range issues {
			score := iss.CalculateUrgency(now)
			if score > bestScore {
				bestScore = score
				bestIssue = iss
				bestProject = pid
				found = true
			}
		}
	}

	return bestIssue, bestProject, found
}

func (w *InternalIssueWorker) createJob(ctx context.Context, iss issue.Issue, projectID string) (*job.Job, error) {
	id, err := generateWorkerID()
	if err != nil {
		return nil, err
	}

	j := job.NewFromInternalIssue(id, iss.ID, projectID, iss.CalculateUrgency(time.Now()))
	if err := j.Start(); err != nil {
		return nil, fmt.Errorf("start job: %w", err)
	}

	if err := w.jobQueue.Enqueue(ctx, j); err != nil {
		return nil, fmt.Errorf("enqueue job: %w", err)
	}

	w.logger.Info("created job from internal issue",
		ports.F("job_id", j.ID),
		ports.F("issue_id", iss.ID),
		ports.F("project_id", projectID),
	)
	return j, nil
}

func (w *InternalIssueWorker) processJob(ctx context.Context, j *job.Job, jobCancel context.CancelFunc, sem <-chan struct{}) {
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

	// Heartbeat goroutine.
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

	if err := w.processor.Execute(ctx, j); err != nil {
		w.logger.Error("job processing failed",
			ports.F("job_id", j.ID),
			ports.F("error", err.Error()),
		)
	}

	jobCancel()
	<-hbDone
}

func (w *InternalIssueWorker) CancelJob(jobID string) {
	w.mu.Lock()
	cancel, ok := w.jobCancels[jobID]
	w.mu.Unlock()
	if ok {
		w.logger.Info("cancelling job", ports.F("job_id", jobID))
		cancel()
	}
}

func (w *InternalIssueWorker) Stop() {
	if w.cancel != nil {
		w.cancel()
	}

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
		w.logger.Info("internal issue worker stopped")
	case <-time.After(10 * time.Second):
		w.logger.Warn("internal issue worker shutdown timed out after 10s")
	}
}

func generateWorkerID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate job ID: %w", err)
	}
	return fmt.Sprintf("job-%x", b), nil
}
