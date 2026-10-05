package wire

import (
	"context"
	"testing"

	jobmachinebridge "naokiagents/service/adapters/jobqueue/jobmachine"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/infrastructure/postgresql"
)

func TestBuildJobQueue_DefaultPgsql(t *testing.T) {
	pg := postgresql.New(nil)
	q, err := buildJobQueue("", pg)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := q.(*jobmachinebridge.Queue); !ok {
		t.Fatalf("got %T", q)
	}
}

func TestBuildJobQueue_Pgsql(t *testing.T) {
	pg := postgresql.New(nil)
	q, err := buildJobQueue("pgsql", pg)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := q.(*jobmachinebridge.Queue); !ok {
		t.Fatalf("got %T", q)
	}
}

func TestBuildJobQueue_Memory(t *testing.T) {
	q, err := buildJobQueue("memory", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := q.(*jobmachinebridge.Queue); !ok {
		t.Fatalf("got %T", q)
	}
	// Only the memory driver works without a database.
	if _, err := q.Enqueue(context.Background(), job.Job{Kind: job.KindExecution, Idempotency: "k"}); err != nil {
		t.Fatalf("enqueue on the memory queue: %v", err)
	}
}

func TestBuildJobQueue_Unsupported(t *testing.T) {
	_, err := buildJobQueue("redis", nil)
	if err == nil {
		t.Fatal("expected error")
	}
}
