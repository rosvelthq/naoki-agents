package sessionagent

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

type stubWrites struct {
	interaction []agentloopsvc.Tool
	session     []agentloopsvc.Tool
	full        []agentloopsvc.Tool
	lastScope   *interfaces.SessionToolScope
}

func (s stubWrites) Tools(string) []agentloopsvc.Tool            { return s.full }
func (s stubWrites) InteractionTools(string) []agentloopsvc.Tool { return s.interaction }
func (s stubWrites) TicketTools(string) []agentloopsvc.Tool      { return nil }
func (s stubWrites) SessionTools(_ string, scope interfaces.SessionToolScope) []agentloopsvc.Tool {
	if s.lastScope != nil {
		*s.lastScope = scope
	}
	return s.session
}

type stubLoop struct{}

func (stubLoop) Run(context.Context, agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	return agentloopsvc.RunResult{}, nil
}

type namedTool struct{ name string }

func (t namedTool) Schema() output.ToolSchema {
	return output.ToolSchema{Name: t.name, Description: t.name}
}
func (namedTool) Execute(context.Context, output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return agentloopsvc.ToolOutput{}, nil
}
func (t namedTool) ToHumanString(output.LLMToolCall) string { return t.name }

func TestTools_IncludesWorkspaceAndSessionWriteTools(t *testing.T) {
	var scope interfaces.SessionToolScope
	svc := NewService(Deps{
		Writes: stubWrites{
			session: []agentloopsvc.Tool{
				namedTool{name: "naoki_ask_user"},
				namedTool{name: "naoki_update_ticket"},
				namedTool{name: "naoki_create_agent"},
			},
			full:      []agentloopsvc.Tool{namedTool{name: "naoki_delete_project"}},
			lastScope: &scope,
		},
		Tickets:  &testutil.MockTicketRepository{},
		Trackers: &testutil.MockTicketTrackerRepository{},
		Links:    &testutil.MockVCSRepositoryLinkRepository{},
		Envs:     &testutil.MockEnvironmentRepository{},
		Provider: &testutil.MockEnvironmentsProvider{},
		Loop:     stubLoop{},
	}).(*service)

	tk := &ticket.Ticket{ID: "s1", Kind: ticket.KindInteractive}
	got, err := svc.tools(context.Background(), toolsRequest{
		AccountID: "acct-1",
		Ticket:    tk,
		ProjectID: "p1",
		OrgID:     "o1",
	})
	if err != nil {
		t.Fatalf("tools: %v", err)
	}

	if scope.TicketID != "s1" || scope.ProjectID != "p1" {
		t.Errorf("scope = %+v, want ticket s1 in project p1", scope)
	}

	names := map[string]bool{}
	for _, tool := range got {
		names[tool.Schema().Name] = true
	}
	for _, want := range []string{
		"naoki_ask_user", "naoki_update_ticket", "naoki_create_agent",
		"naoki_enable_workspace", "naoki_refresh_session_summary",
		"write_file", "read_file", "shell_run",
	} {
		if !names[want] {
			t.Errorf("missing %s", want)
		}
	}
	// The org-wide PM surface stays with chat.
	for _, banned := range []string{"naoki_list_tickets", "naoki_delete_project", "naoki_plan_backlog"} {
		if names[banned] {
			t.Errorf("must not include %s", banned)
		}
	}
}

func TestTools_ScopeFallsBackToTicketTracker(t *testing.T) {
	var scope interfaces.SessionToolScope
	svc := NewService(Deps{
		Writes:  stubWrites{lastScope: &scope},
		Tickets: &testutil.MockTicketRepository{},
		Trackers: &testutil.MockTicketTrackerRepository{
			GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
				return &tickettracker.TicketTracker{ID: id, ProjectID: "p-from-tracker"}, nil
			},
		},
		Links: &testutil.MockVCSRepositoryLinkRepository{},
		Loop:  stubLoop{},
	}).(*service)

	if _, err := svc.tools(context.Background(), toolsRequest{
		AccountID: "acct-1",
		Ticket:    &ticket.Ticket{ID: "s1", TicketTrackerID: "tr-1", Kind: ticket.KindInteractive},
	}); err != nil {
		t.Fatalf("tools: %v", err)
	}
	if scope.ProjectID != "p-from-tracker" {
		t.Errorf("project = %q, want p-from-tracker", scope.ProjectID)
	}
}
