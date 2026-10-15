package sessionagent

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/vcs"
)

type stubUserMemory struct{ interfaces.UserMemoryService }

func (stubUserMemory) Tools(accountID string) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{namedTool{name: "naoki_remember_preference"}}
}

type stubSessionMemory struct {
	interfaces.SessionMemoryService
	scope    interfaces.SessionMemoryScope
	threadID string
}

func (s *stubSessionMemory) Tools(scope interfaces.SessionMemoryScope, _, threadID, _ string, _ interfaces.MemoryUseCollector) []agentloopsvc.Tool {
	s.scope, s.threadID = scope, threadID
	return []agentloopsvc.Tool{namedTool{name: "memory_search"}, namedTool{name: "memory_read"}, namedTool{name: "memory_save"}, namedTool{name: "naoki_propose_directive"}}
}

func memoryToolNames(t *testing.T, links *testutil.MockVCSRepositoryLinkRepository, sessions *stubSessionMemory) map[string]bool {
	t.Helper()
	deps := Deps{
		Tickets:       &testutil.MockTicketRepository{},
		Trackers:      &testutil.MockTicketTrackerRepository{},
		Links:         links,
		Loop:          stubLoop{},
		UserMemory:    stubUserMemory{},
		SessionMemory: sessions,
	}
	svc := NewService(deps).(*service)
	got, err := svc.tools(context.Background(), toolsRequest{
		AccountID: "acct-1",
		Ticket:    &ticket.Ticket{ID: "s1", Kind: ticket.KindInteractive},
		ProjectID: "p1",
		OrgID:     "o1",
		ThreadID:  "thread-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range got {
		names[tool.Schema().Name] = true
	}
	return names
}

func TestTools_MemoryToolsAreBoundToTheProjectRepositories(t *testing.T) {
	sessions := &stubSessionMemory{}
	links := &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{Repository: vcs.Repository{ID: "r1", FullName: "acme/api"}}}, nil
		},
	}
	names := memoryToolNames(t, links, sessions)
	for _, want := range []string{"naoki_remember_preference", "memory_search", "memory_read", "memory_save", "naoki_propose_directive"} {
		if !names[want] {
			t.Errorf("missing %s", want)
		}
	}
	s := sessions.scope
	if s.OrganizationID != "o1" || s.ProjectID != "p1" || len(s.Repositories) != 1 || s.Repositories[0].ID != "r1" || s.Repositories[0].Name != "acme/api" {
		t.Fatalf("scope = %+v", s)
	}
	if sessions.threadID != "thread-1" {
		t.Fatalf("thread = %q", sessions.threadID)
	}
}

func TestTools_NoSessionMemoryToolsWithoutTheRepositoryList(t *testing.T) {
	failing := &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
			return nil, errors.New("down")
		},
	}
	names := memoryToolNames(t, failing, &stubSessionMemory{})
	if !names["naoki_remember_preference"] || names["memory_search"] || names["naoki_propose_directive"] {
		t.Fatalf("tools = %v", names)
	}
}
