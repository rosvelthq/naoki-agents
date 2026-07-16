package sessionagent

import (
	"context"
	"testing"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type stubWrites struct {
	interaction []agentloopsvc.Tool
	full        []agentloopsvc.Tool
}

func (s stubWrites) Tools(string) []agentloopsvc.Tool            { return s.full }
func (s stubWrites) InteractionTools(string) []agentloopsvc.Tool { return s.interaction }
func (s stubWrites) SimpleTools(string) []agentloopsvc.Tool      { return s.interaction }
func (s stubWrites) TicketTools(string) []agentloopsvc.Tool      { return nil }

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

func TestTools_IncludesWorkspaceToolsAndExcludesPM(t *testing.T) {
	svc := NewService(Deps{
		Writes: stubWrites{
			interaction: []agentloopsvc.Tool{namedTool{name: "naoki_ask_user"}},
			full:        []agentloopsvc.Tool{namedTool{name: "naoki_create_ticket"}},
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

	names := map[string]bool{}
	for _, tool := range got {
		names[tool.Schema().Name] = true
	}
	for _, want := range []string{
		"naoki_ask_user", "naoki_enable_workspace", "naoki_refresh_session_summary",
		"write_file", "read_file", "shell_run",
	} {
		if !names[want] {
			t.Errorf("missing %s", want)
		}
	}
	for _, banned := range []string{"naoki_list_tickets", "naoki_create_ticket", "naoki_plan_backlog"} {
		if names[banned] {
			t.Errorf("must not include %s", banned)
		}
	}
}
