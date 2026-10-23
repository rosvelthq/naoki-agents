package sessionagent

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/sessionmemory"
	"naokiagents/service/core/application/usecases/testutil"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type counterNotes struct {
	*memorytest.OrgNotes
	mu     sync.Mutex
	calls  int
	deltas [][]memory.CounterDelta
	err    error
}

func (r *counterNotes) ApplyCounters(ctx context.Context, orgID string, deltas []memory.CounterDelta) error {
	r.mu.Lock()
	r.calls++
	r.deltas = append(r.deltas, append([]memory.CounterDelta(nil), deltas...))
	err := r.err
	r.mu.Unlock()
	if err != nil {
		return err
	}
	return r.OrgNotes.ApplyCounters(ctx, orgID, deltas)
}

func (r *counterNotes) counters() (int, [][]memory.CounterDelta) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls, append([][]memory.CounterDelta(nil), r.deltas...)
}

type memoryToolLoop struct {
	name string
	id   string
}

func (l memoryToolLoop) Run(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	for _, tool := range in.Tools {
		if tool.Schema().Name != l.name {
			continue
		}
		args, _ := json.Marshal(map[string]string{"id": l.id, "query": "find this"})
		call := output.LLMToolCall{ID: "memory-call", Name: l.name, Arguments: args}
		in.Events.OnToolCall(ctx, agentloopsvc.ToolCallEvent{Call: call, Tool: tool})
		out, err := tool.Execute(ctx, call)
		if in.Events.OnToolResult != nil {
			in.Events.OnToolResult(ctx, agentloopsvc.ToolResultEvent{Call: call, Tool: tool, Output: out, Err: err})
		}
		return agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}, err
	}
	return agentloopsvc.RunResult{}, errors.New("memory tool was not registered")
}

type memoryUseLogger struct {
	mu      sync.Mutex
	entries int
}

func (l *memoryUseLogger) With(func(domainlog.Unknown) domainlog.Unknown) output.Logger { return l }
func (l *memoryUseLogger) Log(domainlog.Writable) {
	l.mu.Lock()
	l.entries++
	l.mu.Unlock()
}
func (l *memoryUseLogger) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.entries
}

func TestRunTurnRecordsReadMemoryOnce(t *testing.T) {
	orgID, projectID, repoID := memorytest.ID(1), memorytest.ID(2), memorytest.ID(3)
	notes := &counterNotes{OrgNotes: memorytest.NewOrgNotes()}
	id := notes.Put(memory.OrgNote{OrganizationID: orgID, ProjectID: projectID, RepositoryID: repoID,
		Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent, Title: "Run tests", Body: "go test ./...", ContentHash: "tests"})
	memorySvc := sessionmemory.NewService(notes, &memorytest.PlatformNotes{})
	svc := memoryUseService(t, memorySvc, projectID, repoID, memoryToolLoop{name: "memory_read", id: id}, nil)
	uses := memorySvc.NewUseCollector()
	uses.Use(id) // The same note was also present in the prompt body.

	if _, err := svc.RunTurn(context.Background(), memoryUseRequest(orgID, projectID, uses)); err != nil {
		t.Fatal(err)
	}
	calls, batches := notes.counters()
	if calls != 1 || len(batches) != 1 || len(batches[0]) != 1 {
		t.Fatalf("counter batches = %d %#v", calls, batches)
	}
	delta := batches[0][0]
	if delta.NoteID != id || delta.Uses != 1 || delta.Helpful != 0 || delta.Harmful != 0 || delta.UsedAt.IsZero() {
		t.Fatalf("delta = %+v", delta)
	}
}

func TestRunTurnDoesNotRecordMemorySearch(t *testing.T) {
	orgID, projectID, repoID := memorytest.ID(11), memorytest.ID(12), memorytest.ID(13)
	notes := &counterNotes{OrgNotes: memorytest.NewOrgNotes()}
	id := notes.Put(memory.OrgNote{OrganizationID: orgID, ProjectID: projectID, RepositoryID: repoID,
		Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent, Title: "Searchable", Body: "find this", ContentHash: "search"})
	memorySvc := sessionmemory.NewService(notes, &memorytest.PlatformNotes{})
	svc := memoryUseService(t, memorySvc, projectID, repoID, memoryToolLoop{name: "memory_search", id: id}, nil)

	if _, err := svc.RunTurn(context.Background(), memoryUseRequest(orgID, projectID, memorySvc.NewUseCollector())); err != nil {
		t.Fatal(err)
	}
	if calls, batches := notes.counters(); calls != 0 || len(batches) != 0 {
		t.Fatalf("search wrote counters: %d %#v", calls, batches)
	}
}

func TestRunTurnLogsCounterRecordingFailure(t *testing.T) {
	orgID, projectID, repoID := memorytest.ID(21), memorytest.ID(22), memorytest.ID(23)
	notes := &counterNotes{OrgNotes: memorytest.NewOrgNotes(), err: errors.New("database unavailable")}
	id := notes.Put(memory.OrgNote{OrganizationID: orgID, ProjectID: projectID, RepositoryID: repoID,
		Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent, Title: "Read me", Body: "body", ContentHash: "failure"})
	memorySvc := sessionmemory.NewService(notes, &memorytest.PlatformNotes{})
	logger := &memoryUseLogger{}
	svc := memoryUseService(t, memorySvc, projectID, repoID, memoryToolLoop{name: "memory_read", id: id}, logger)

	if _, err := svc.RunTurn(context.Background(), memoryUseRequest(orgID, projectID, memorySvc.NewUseCollector())); err != nil {
		t.Fatalf("recording failure failed the turn: %v", err)
	}
	if calls, _ := notes.counters(); calls != 1 {
		t.Fatalf("counter calls = %d, want 1", calls)
	}
	if logger.count() != 1 {
		t.Fatalf("warn entries = %d, want 1", logger.count())
	}
}

func memoryUseService(t *testing.T, memorySvc interfaces.SessionMemoryService, projectID, repoID string, loop agentloopsvc.AgentLoop, logger output.Logger) *service {
	t.Helper()
	return NewService(Deps{
		Tickets:  &testutil.MockTicketRepository{},
		Trackers: &testutil.MockTicketTrackerRepository{},
		Links: &testutil.MockVCSRepositoryLinkRepository{ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{Repository: vcs.Repository{ID: repoID, FullName: "acme/api"}}}, nil
		}},
		Loop:          loop,
		LLM:           &stubLLM{},
		SessionMemory: memorySvc,
		Logger:        logger,
	}).(*service)
}

func memoryUseRequest(orgID, projectID string, uses interfaces.MemoryUseCollector) interfaces.SessionAgentTurnRequest {
	return interfaces.SessionAgentTurnRequest{
		AccountID: memorytest.ID(90), OrgID: orgID, ProjectID: projectID, ThreadID: "thread", Model: "model", LLM: &stubLLM{}, MemoryUse: uses,
		Ticket: &ticket.Ticket{ID: "ticket", OrganizationID: orgID},
	}
}
