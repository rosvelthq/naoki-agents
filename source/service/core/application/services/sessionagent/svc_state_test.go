package sessionagent

import (
	"context"
	"sync"
	"testing"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type recordingKeeper struct {
	mu    sync.Mutex
	turns []interfaces.SessionStateTurn
}

func (k *recordingKeeper) Keep(_ context.Context, turn interfaces.SessionStateTurn) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.turns = append(k.turns, turn)
}

// toolLoop calls one tool and answers, like a short real turn.
type toolLoop struct{}

func (toolLoop) Run(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	call := output.LLMToolCall{ID: "c1", Name: "read_file"}
	in.Events.OnToolCall(ctx, agentloopsvc.ToolCallEvent{Call: call, Tool: previewTool{"src/app.ts"}})
	return agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone, FinalMessage: "Read the app."}, nil
}

type previewTool struct{ preview string }

func (previewTool) Schema() output.ToolSchema { return output.ToolSchema{Name: "read_file"} }
func (previewTool) Execute(context.Context, output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return agentloopsvc.ToolOutput{}, nil
}
func (p previewTool) ToHumanString(output.LLMToolCall) string { return p.preview }

func TestRunTurnHandsTheFinishedTurnToTheStateKeeper(t *testing.T) {
	keeper := &recordingKeeper{}
	svc := NewService(Deps{
		Tickets:     &testutil.MockTicketRepository{},
		Trackers:    &testutil.MockTicketTrackerRepository{},
		Links:       &testutil.MockVCSRepositoryLinkRepository{},
		Loop:        toolLoop{},
		LLM:         &stubLLM{},
		StateKeeper: keeper,
	})
	res, err := svc.RunTurn(context.Background(), interfaces.SessionAgentTurnRequest{
		AccountID: "acct-1",
		Ticket:    &ticket.Ticket{ID: "tk-1", OrganizationID: "org-1"},
		ProjectID: "p1",
		ThreadID:  "th-1",
		Model:     "turn/model",
		History: []output.LLMMessage{
			{Role: output.LLMRoleSystem, Content: "system"},
			{Role: output.LLMRoleUser, Content: "older ask"},
			{Role: output.LLMRoleAssistant, Content: "older answer"},
			{Role: output.LLMRoleUser, Content: "Read the app please"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalMessage != "Read the app." {
		t.Fatalf("final = %q", res.FinalMessage)
	}
	if len(keeper.turns) != 1 {
		t.Fatalf("keeper got %d turns, want 1", len(keeper.turns))
	}
	got := keeper.turns[0]
	if got.OrganizationID != "org-1" || got.ProjectID != "p1" || got.AccountID != "acct-1" || got.TicketID != "tk-1" || got.ThreadID != "th-1" || got.Model != "turn/model" {
		t.Errorf("identity = %+v", got)
	}
	if got.UserMessage != "Read the app please" || got.FinalMessage != "Read the app." || got.StopReason != string(agentloopsvc.StopDone) {
		t.Errorf("turn = %+v", got)
	}
	if len(got.ToolCalls) != 1 || got.ToolCalls[0].Name != "read_file" || got.ToolCalls[0].Preview != "src/app.ts" {
		t.Errorf("calls = %+v", got.ToolCalls)
	}
}

type stubLLM struct{}

func (stubLLM) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}
func (stubLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}
func (stubLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }
