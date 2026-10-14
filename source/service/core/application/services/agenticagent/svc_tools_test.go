package agenticagent

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type namedTool struct{ name string }

func (t namedTool) Schema() output.ToolSchema {
	return output.ToolSchema{Name: t.name, Description: t.name}
}
func (t namedTool) Execute(context.Context, output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return agentloopsvc.ToolOutput{}, nil
}
func (t namedTool) ToHumanString(output.LLMToolCall) string { return t.name }

type stubReads struct{}

func (stubReads) Tools() []agentloopsvc.Tool {
	return []agentloopsvc.Tool{namedTool{name: "naoki_get_ticket"}}
}

type stubWrites struct{}

func (stubWrites) Tools(string, string) []agentloopsvc.Tool     { return nil }
func (stubWrites) HelpTools(string, string) []agentloopsvc.Tool { return nil }
func (stubWrites) InteractionTools(string) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{namedTool{name: "naoki_ask_user"}}
}
func (stubWrites) TicketTools(string) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{namedTool{name: "naoki_transition_ticket"}, namedTool{name: "naoki_update_ticket"}}
}
func (stubWrites) SessionTools(string, interfaces.SessionToolScope) []agentloopsvc.Tool { return nil }
func (stubWrites) MCPTools(string) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{namedTool{name: "naoki_list_mcp_servers"}}
}
func (stubWrites) GitHubTools(string) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{namedTool{name: "naoki_connect_github"}}
}

type stubDispatch struct{}

func (stubDispatch) Enqueue(context.Context, ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	return []job.Job{{ID: "job-1"}}, nil
}

type recordingLoop struct{ toolNames []string }

func (l *recordingLoop) Run(_ context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	for _, tool := range in.Tools {
		l.toolNames = append(l.toolNames, tool.Schema().Name)
	}
	return agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}, nil
}

func newTestService(loop agentloopsvc.AgentLoop, dispatch interfaces.JobDispatchService) interfaces.AgenticAgentService {
	return NewService(Deps{
		Reads:    stubReads{},
		Writes:   stubWrites{},
		Tickets:  &testutil.MockTicketRepository{},
		Trackers: &testutil.MockTicketTrackerRepository{},
		Dispatch: dispatch,
		LLM:      nil,
		Loop:     loop,
	})
}

type stubLLM struct{}

func (stubLLM) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}
func (stubLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}
func (stubLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

func TestRunTurn_ToolsetComposition(t *testing.T) {
	loop := &recordingLoop{}
	svc := newTestService(loop, stubDispatch{})

	_, err := svc.RunTurn(context.Background(), interfaces.AgenticAgentTurnRequest{
		AccountID: "acc-1",
		Ticket:    &ticket.Ticket{ID: "tk-1", Kind: ticket.KindStandard},
		LLM:       stubLLM{},
	})
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}

	want := map[string]bool{
		"naoki_get_ticket":        false,
		"naoki_ask_user":          false,
		"naoki_transition_ticket": false,
		"naoki_update_ticket":     false,
		"naoki_trigger_execution": false,
		"naoki_list_mcp_servers":  false,
		"naoki_connect_github":    false,
	}
	for _, name := range loop.toolNames {
		if _, ok := want[name]; ok {
			want[name] = true
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("toolset missing %s (got %v)", name, loop.toolNames)
		}
	}
}

func TestRunTurn_NoDispatchNoTriggerTool(t *testing.T) {
	loop := &recordingLoop{}
	svc := newTestService(loop, nil)

	_, err := svc.RunTurn(context.Background(), interfaces.AgenticAgentTurnRequest{
		AccountID: "acc-1",
		Ticket:    &ticket.Ticket{ID: "tk-1", Kind: ticket.KindStandard},
		LLM:       stubLLM{},
	})
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	for _, name := range loop.toolNames {
		if name == "naoki_trigger_execution" {
			t.Fatal("trigger execution tool must not be registered when job dispatch is disabled")
		}
	}
}

// A session-origin (INTERACTIVE) ticket can also run an agentic turn: Kind is
// only the creation origin, not a capability gate.
func TestRunTurn_AcceptsInteractiveTicket(t *testing.T) {
	svc := newTestService(&recordingLoop{}, nil)
	_, err := svc.RunTurn(context.Background(), interfaces.AgenticAgentTurnRequest{
		AccountID: "acc-1",
		Ticket:    &ticket.Ticket{ID: "tk-1", Kind: ticket.KindInteractive},
		LLM:       stubLLM{},
	})
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
}

// Web and MCP meta-tools are optional wiring: with no providers the turn still
// runs, just without them. The kill-switch must not cost the agent its base
// surface.
func TestRunTurn_WebAndMCPOptional(t *testing.T) {
	loop := &recordingLoop{}
	svc := newTestService(loop, stubDispatch{})

	_, err := svc.RunTurn(context.Background(), interfaces.AgenticAgentTurnRequest{
		AccountID: "acc-1",
		Ticket:    &ticket.Ticket{ID: "tk-1", Kind: ticket.KindStandard},
		LLM:       stubLLM{},
	})
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	for _, name := range loop.toolNames {
		switch name {
		case "web_search", "web_fetch", "mcp_list_servers", "mcp_list_tools", "mcp_call_tool":
			t.Errorf("unwired provider still registered %s", name)
		}
	}
}

// Git is read-only here: a mention-triggered turn inspects an environment
// somebody else booted, and must never gain a way to write to the checkout.
func TestRunTurn_GitReadOnlyNoCommit(t *testing.T) {
	loop := &recordingLoop{}
	svc := NewService(Deps{
		Reads:    stubReads{},
		Writes:   stubWrites{},
		Tickets:  &testutil.MockTicketRepository{},
		Trackers: &testutil.MockTicketTrackerRepository{},
		Dispatch: stubDispatch{},
		Loop:     loop,
		Envs:     &testutil.MockEnvironmentRepository{},
		Provider: &testutil.MockEcosystem{},
	})

	_, err := svc.RunTurn(context.Background(), interfaces.AgenticAgentTurnRequest{
		AccountID: "acc-1",
		Ticket:    &ticket.Ticket{ID: "tk-1", Kind: ticket.KindStandard},
		LLM:       stubLLM{},
	})
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}

	want := map[string]bool{"git_status": false, "git_diff": false, "git_log": false}
	for _, name := range loop.toolNames {
		if _, ok := want[name]; ok {
			want[name] = true
		}
		switch name {
		case "git_commit", "write_file", "edit_file", "apply_patch", "shell_run":
			t.Errorf("agentic must not get write tool %s", name)
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("toolset missing %s (got %v)", name, loop.toolNames)
		}
	}
}
