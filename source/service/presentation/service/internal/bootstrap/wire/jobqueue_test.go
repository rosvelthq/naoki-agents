package wire

import (
	"context"
	"database/sql"
	"testing"

	jobqueuememory "naokiagents/service/adapters/jobqueue/memory"
	jobqueuepg "naokiagents/service/adapters/jobqueue/postgresql"
	"naokiagents/service/infrastructure/postgresql"
)

func TestBuildJobQueue_DefaultPgsql(t *testing.T) {
	pg := postgresql.New(nil)
	q, err := buildJobQueue("", pg)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := q.(*jobqueuepg.Repository); !ok {
		t.Fatalf("got %T", q)
	}
}

func TestBuildJobQueue_Pgsql(t *testing.T) {
	pg := postgresql.New(nil)
	q, err := buildJobQueue("pgsql", pg)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := q.(*jobqueuepg.Repository); !ok {
		t.Fatalf("got %T", q)
	}
}

func TestBuildJobQueue_Memory(t *testing.T) {
	q, err := buildJobQueue("memory", nil)
	if err != nil {
		t.Fatal(err)
	}
	mq, ok := q.(*jobqueuememory.Queue)
	if !ok {
		t.Fatalf("got %T", q)
	}
	if mq.ProjectRepos != nil {
		t.Fatal("ProjectRepos should stay nil without a DB")
	}
}

func TestBuildJobQueue_MemoryWiresProjectRepos(t *testing.T) {
	db, err := sql.Open("pgx", "postgres://unused")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	q, err := buildJobQueue("memory", postgresql.New(db))
	if err != nil {
		t.Fatal(err)
	}
	mq, ok := q.(*jobqueuememory.Queue)
	if !ok {
		t.Fatalf("got %T", q)
	}
	if mq.ProjectRepos == nil {
		t.Fatal("expected ProjectRepos when DB is present")
	}
}

func TestLinkRepositoryIDsByProject_EmptyProject(t *testing.T) {
	fn := linkRepositoryIDsByProject(postgresql.New(nil))
	ids, err := fn(context.Background(), "")
	if err != nil || ids != nil {
		t.Fatalf("ids=%v err=%v", ids, err)
	}
}

func TestBuildJobQueue_Unsupported(t *testing.T) {
	_, err := buildJobQueue("redis", nil)
	if err == nil {
		t.Fatal("expected error")
	}
}
