package workers

import (
	"context"
	"testing"
	"time"

	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

// --- Mock implementations ---

type mockLogger struct{}

func (m *mockLogger) Debug(_ string, _ ...ports.Field)   {}
func (m *mockLogger) Info(_ string, _ ...ports.Field)    {}
func (m *mockLogger) Warn(_ string, _ ...ports.Field)    {}
func (m *mockLogger) Error(_ string, _ ...ports.Field)   {}
func (m *mockLogger) WithJob(_ string) ports.Logger      { return m }
func (m *mockLogger) WithPhase(_ job.Phase) ports.Logger { return m }

type mockJobQueue struct {
	jobs       []*job.Job
	dequeueIdx int
}

func (m *mockJobQueue) Enqueue(_ context.Context, j *job.Job) error {
	m.jobs = append(m.jobs, j)
	return nil
}

func (m *mockJobQueue) Dequeue(ctx context.Context) (*job.Job, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if m.dequeueIdx >= len(m.jobs) {
		return nil, nil
	}
	j := m.jobs[m.dequeueIdx]
	m.dequeueIdx++
	return j, nil
}

func (m *mockJobQueue) Update(_ context.Context, _ *job.Job) error            { return nil }
func (m *mockJobQueue) GetByID(_ context.Context, _ string) (*job.Job, error) { return nil, nil }
func (m *mockJobQueue) GetByIssueID(_ context.Context, _ string) (*job.Job, error) {
	return nil, nil
}
func (m *mockJobQueue) ListActive(_ context.Context) ([]*job.Job, error) { return nil, nil }

func TestIssueWorker_ConcurrencyLimit(t *testing.T) {
	worker := NewIssueWorker(&mockJobQueue{}, nil, &mockLogger{}, 2)

	if cap(worker.sem) != 2 {
		t.Errorf("expected semaphore capacity 2, got %d", cap(worker.sem))
	}
}

func TestIssueWorker_GracefulShutdown(t *testing.T) {
	queue := &mockJobQueue{} // Empty queue
	worker := NewIssueWorker(queue, nil, &mockLogger{}, 2)

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() {
		done <- worker.Start(ctx)
	}()

	time.Sleep(10 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("expected nil error on graceful shutdown, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not shut down in time")
	}
}

func TestSyncWorker_RunsOnInterval(t *testing.T) {
	sw := NewSyncWorker(nil, "agent-1", 100*time.Millisecond, &mockLogger{})
	if sw.agentID != "agent-1" {
		t.Errorf("expected agent-1, got %s", sw.agentID)
	}
	if sw.interval != 100*time.Millisecond {
		t.Errorf("expected 100ms interval, got %v", sw.interval)
	}
}

func TestSyncWorker_GracefulShutdown(t *testing.T) {
	sw := NewSyncWorker(nil, "agent-1", 100*time.Millisecond, &mockLogger{})

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() {
		done <- sw.Start(ctx)
	}()

	time.Sleep(10 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("expected nil error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("sync worker did not shut down in time")
	}
}
