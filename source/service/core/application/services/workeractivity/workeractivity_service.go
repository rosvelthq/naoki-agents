// Package workeractivity batches worker job liveness writes to the queue.
package workeractivity

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/application/interfaces"
	workeractivitylib "naokiagents/service/core/application/library/workeractivity"
	"naokiagents/service/core/ports/output"
)

type service struct {
	batch   output.JobQueue
	mu      sync.Mutex
	pending map[string]struct{}
}

var _ interfaces.WorkerActivityService = (*service)(nil)

// NewService returns a worker activity batcher wired to queue and starts its flush loop.
func NewService(ctx context.Context, queue output.JobQueue) interfaces.WorkerActivityService {
	if queue == nil {
		return workeractivitylib.Noop
	}
	s := &service{
		batch:   queue,
		pending: map[string]struct{}{},
	}
	go s.run(ctx)
	return s
}

func (s *service) Touch(_ context.Context, jobID string) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return
	}
	s.mu.Lock()
	s.pending[jobID] = struct{}{}
	s.mu.Unlock()
}

func (s *service) run(ctx context.Context) {
	ticker := time.NewTicker(workeractivitylib.DefaultFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			s.swapAndFlush(context.Background())
			return
		case <-ticker.C:
			s.swapAndFlush(ctx)
		}
	}
}

func (s *service) swapAndFlush(ctx context.Context) {
	ids := s.swapPending()
	if len(ids) == 0 {
		return
	}
	if err := s.batch.TouchActivityBatch(ctx, ids); err != nil {
		log.Printf("workeractivity: TouchActivityBatch failed (%d jobs): %v", len(ids), err)
		s.requeuePending(ids)
	}
}

func (s *service) swapPending() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) == 0 {
		return nil
	}
	next := make(map[string]struct{}, len(s.pending))
	for id := range s.pending {
		next[id] = struct{}{}
	}
	s.pending = map[string]struct{}{}
	ids := make([]string, 0, len(next))
	for id := range next {
		ids = append(ids, id)
	}
	return ids
}

func (s *service) requeuePending(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			s.pending[id] = struct{}{}
		}
	}
}

// flushNow swaps pending IDs and writes them immediately. For tests.
func (s *service) flushNow(ctx context.Context) {
	s.swapAndFlush(ctx)
}

// pendingCount returns how many job IDs are waiting for flush. For tests.
func (s *service) pendingCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending)
}
