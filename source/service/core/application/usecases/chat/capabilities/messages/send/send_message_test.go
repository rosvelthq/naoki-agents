package send_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	agentloophistory "naokiagents/service/core/application/services/agentloop/history"
	"naokiagents/service/core/application/services/sessions/turngate"
	"slices"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	assistanthelp "naokiagents/service/core/application/services/chat/assistanthelp"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	sendmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/domain/memory"
	domainweb "naokiagents/service/core/domain/web"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// ── fakes ────────────────────────────────────────────────────────────────────

type fakeChatRepo struct {
	conv               chat.Conversation
	getErr             error
	leaseResult        chat.LeaseAcquireResult
	leaseErr           error
	appendErr          error
	released           bool
	releaseInterrupted bool
	acquireCalls       int
}

func (f *fakeChatRepo) CreateConversationWithOwner(_ context.Context, conv chat.Conversation, _ string) (chat.Conversation, error) {
	return conv, nil
}
func (f *fakeChatRepo) GetConversation(_ context.Context, _ string) (chat.Conversation, error) {
	if f.getErr != nil {
		return chat.Conversation{}, f.getErr
	}
	return f.conv, nil
}
func (f *fakeChatRepo) ListConversations(_ context.Context, _ string, _ bool) ([]chat.Conversation, error) {
	return nil, nil
}
func (f *fakeChatRepo) UpdateConversation(_ context.Context, _ chat.Conversation) error { return nil }
func (f *fakeChatRepo) AppendMessage(_ context.Context, msg chat.Message) (chat.Message, error) {
	if f.appendErr != nil {
		return chat.Message{}, f.appendErr
	}
	if msg.ID == "" {
		msg.ID = "msg-1"
	}
	msg.Position = 1
	return msg, nil
}
func (f *fakeChatRepo) ListMessages(_ context.Context, _ string, _ int64, _ int) ([]chat.Message, error) {
	return nil, nil
}
func (f *fakeChatRepo) GetMessage(_ context.Context, _, _ string) (chat.Message, error) {
	return chat.Message{}, nil
}
func (f *fakeChatRepo) AcquireSendLease(_ context.Context, _, _, _ string, _ time.Duration) (chat.LeaseAcquireResult, error) {
	f.acquireCalls++
	return f.leaseResult, f.leaseErr
}
func (f *fakeChatRepo) ReleaseSendLease(_ context.Context, _, _ string, interrupted bool) error {
	f.released = true
	f.releaseInterrupted = interrupted
	return nil
}

type fakeLoop struct {
	result agentloopsvc.RunResult
	err    error
}

func (f *fakeLoop) Run(_ context.Context, _ agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	return f.result, f.err
}

type recordingLoop struct {
	tools []agentloopsvc.Tool
}

func (r *recordingLoop) Run(_ context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	r.tools = in.Tools
	return agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}, nil
}

type conversationRecordingLoop struct {
	conversation agentloopsvc.Conversation
}

type fakePlatformNotes struct {
	refs []memory.NoteRef
	note *memory.PlatformNote
	err  error
}

func (f fakePlatformNotes) ListIndex(context.Context, string, []string) ([]memory.NoteRef, error) {
	return f.refs, f.err
}
func (f fakePlatformNotes) Search(context.Context, string, []string, int) ([]memory.NoteRef, error) {
	return f.refs, f.err
}
func (f fakePlatformNotes) Get(context.Context, string) (*memory.PlatformNote, error) {
	return f.note, f.err
}

func (r *conversationRecordingLoop) Run(_ context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	r.conversation = append(agentloopsvc.Conversation(nil), in.Conversation...)
	return agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}, nil
}

type deltaLoop struct {
	err error
}

func (d *deltaLoop) Run(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	if in.Events != nil && in.Events.OnContentDelta != nil {
		in.Events.OnContentDelta(ctx, "partial")
	}
	if d.err != nil {
		return agentloopsvc.RunResult{}, d.err
	}
	return agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}, nil
}

type cancelRecordingLoop struct {
	runCtx context.Context
}

func (c *cancelRecordingLoop) Run(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	c.runCtx = ctx
	if in.Events != nil && in.Events.OnContentDelta != nil {
		in.Events.OnContentDelta(ctx, "partial")
	}
	return agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}, nil
}

type fakeLLM struct{}

func (fakeLLM) Complete(_ context.Context, _ []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}
func (fakeLLM) SendMessage(_ context.Context, _ []output.LLMMessage, _ []output.ToolSchema, _ output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{FinishReason: output.FinishStop}, nil
}
func (fakeLLM) ModelLimits(_ string) output.ModelLimits          { return output.ModelLimits{} }
func (fakeLLM) PreflightModel(_ context.Context, _ string) error { return nil }

type fakeLLMPreflight struct {
	fakeLLM
	err error
}

func (f *fakeLLMPreflight) PreflightModel(_ context.Context, _ string) error { return f.err }

// ── helpers ───────────────────────────────────────────────────────────────────

type stubAssistantReads struct{}

func (stubAssistantReads) Tools() []agentloopsvc.Tool { return nil }

type namedTool struct{ name string }

func (t namedTool) Schema() output.ToolSchema { return output.ToolSchema{Name: t.name} }
func (namedTool) Execute(context.Context, output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return agentloopsvc.ToolOutput{}, nil
}
func (t namedTool) ToHumanString(output.LLMToolCall) string { return t.name }

func namedTools(names ...string) []agentloopsvc.Tool {
	tools := make([]agentloopsvc.Tool, len(names))
	for i, name := range names {
		tools[i] = namedTool{name: name}
	}
	return tools
}

type surfaceAssistantReads struct{}

func (surfaceAssistantReads) Tools() []agentloopsvc.Tool {
	return namedTools(
		"naoki_get_ticket", "naoki_list_tickets", "naoki_list_threads",
		"naoki_get_thread", "naoki_list_relations", "naoki_list_activity",
	)
}

type helpOnlyWrites struct{}

func (helpOnlyWrites) Tools(string, string) []agentloopsvc.Tool {
	return namedTools("naoki_create_ticket")
}
func (helpOnlyWrites) HelpTools(string, string) []agentloopsvc.Tool {
	return namedTools(
		"naoki_ask_user", "naoki_suggest_actions", "naoki_create_ticket", "naoki_start_session", "naoki_list_projects",
		"naoki_connect_github", "naoki_list_github_installations", "naoki_list_github_repositories",
		"naoki_create_project_from_repository", "naoki_list_project_repos", "naoki_link_repo_to_project",
		"naoki_list_mcp_servers", "naoki_configure_mcp_server", "naoki_delete_mcp_server",
		"naoki_link_mcp_server", "naoki_unlink_mcp_server", "naoki_connect_mcp_server",
	)
}
func (helpOnlyWrites) InteractionTools(string) []agentloopsvc.Tool { return nil }
func (helpOnlyWrites) TicketTools(string) []agentloopsvc.Tool      { return nil }
func (helpOnlyWrites) SessionTools(string, interfaces.SessionToolScope) []agentloopsvc.Tool {
	return nil
}
func (helpOnlyWrites) MCPTools(string) []agentloopsvc.Tool    { return nil }
func (helpOnlyWrites) GitHubTools(string) []agentloopsvc.Tool { return nil }

type disabledPlanTools struct{}

func (disabledPlanTools) Tools(string) []agentloopsvc.Tool { return namedTools("naoki_plan_backlog") }

type stubMCPServers struct{}

func (stubMCPServers) ListForProject(context.Context, string, string) ([]interfaces.MCPServerInfo, error) {
	return nil, nil
}
func (stubMCPServers) ListForOrg(context.Context, string) ([]interfaces.MCPServerInfo, error) {
	return nil, nil
}
func (stubMCPServers) EndpointFor(context.Context, string, string, string) (output.MCPServerEndpoint, error) {
	return output.MCPServerEndpoint{}, nil
}
func (stubMCPServers) EndpointForCatalog(context.Context, string, string) (output.MCPServerEndpoint, error) {
	return output.MCPServerEndpoint{}, nil
}

type stubMCPProvider struct{}

func (stubMCPProvider) ListTools(context.Context, output.MCPServerEndpoint) ([]output.MCPToolDescriptor, error) {
	return nil, nil
}
func (stubMCPProvider) CallTool(context.Context, output.MCPServerEndpoint, string, json.RawMessage) (output.MCPToolResult, error) {
	return output.MCPToolResult{}, nil
}

type stubWebSearch struct{}

func (stubWebSearch) Search(context.Context, output.WebSearchInput) ([]domainweb.SearchResult, error) {
	return nil, nil
}

type fakeConversationHistory struct{}

func (fakeConversationHistory) Tail(context.Context, conversations.Tail) ([]conversations.Message, error) {
	return nil, nil
}

func (fakeConversationHistory) List(context.Context, conversations.List) (conversations.Page, error) {
	return conversations.Page{}, nil
}

func (fakeConversationHistory) LatestEvents(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error) {
	return nil, nil
}

func (fakeConversationHistory) ThreadState(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
	return conversations.ThreadState{}, nil
}

func (fakeConversationHistory) GetMessage(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
	position := int64(1)
	return conversations.Message{ID: q.MessageID, Position: &position}, nil
}

func (fakeConversationHistory) Append(context.Context, conversations.Append) ([]conversations.Message, error) {
	position := int64(2)
	return []conversations.Message{{ID: "turn-ended", Position: &position}}, nil
}

// BuildLLMHistory uses the real builder: these tests exercise the chat turn,
// not a stand-in for how history is assembled.
func (fakeConversationHistory) BuildLLMHistory(ctx context.Context, rows []conversations.Message, opts interfaces.HistoryOptions) ([]output.LLMMessage, error) {
	return agentloophistory.Build(ctx, rows, agentloophistory.Options{Attachments: opts.Attachments, Model: opts.Model, IncludeReasoning: opts.IncludeReasoning})
}

func (fakeConversationHistory) RepairLLMHistory(messages []output.LLMMessage) []output.LLMMessage {
	return agentloophistory.RepairToolHistory(messages)
}

type recordingConversationHistory struct {
	fakeConversationHistory
	appends []conversations.Append
}

func (h *recordingConversationHistory) Append(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error) {
	h.appends = append(h.appends, cmd)
	return h.fakeConversationHistory.Append(ctx, cmd)
}

type windowConversationHistory struct {
	rows []conversations.Message
}

func (windowConversationHistory) LatestEvents(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error) {
	return nil, nil
}

func (h windowConversationHistory) Tail(_ context.Context, q conversations.Tail) ([]conversations.Message, error) {
	start := len(h.rows) - q.MaxRows
	if start < 0 {
		start = 0
	}
	return append([]conversations.Message(nil), h.rows[start:]...), nil
}

func (h windowConversationHistory) List(_ context.Context, q conversations.List) (conversations.Page, error) {
	limit := q.Limit
	if limit <= 0 || limit > len(h.rows) {
		limit = len(h.rows)
	}
	return conversations.Page{Messages: append([]conversations.Message(nil), h.rows[:limit]...)}, nil
}

func (windowConversationHistory) ThreadState(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
	return conversations.ThreadState{}, nil
}

func (windowConversationHistory) GetMessage(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
	position := int64(10)
	return conversations.Message{ID: q.MessageID, Position: &position}, nil
}

func (windowConversationHistory) Append(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
	position := int64(11)
	return []conversations.Message{{ID: "turn-ended", Type: cmd.Messages[0].Type, Position: &position}}, nil
}

func (windowConversationHistory) BuildLLMHistory(ctx context.Context, rows []conversations.Message, opts interfaces.HistoryOptions) ([]output.LLMMessage, error) {
	return agentloophistory.Build(ctx, rows, agentloophistory.Options{Attachments: opts.Attachments, Model: opts.Model, IncludeReasoning: opts.IncludeReasoning})
}

func (windowConversationHistory) RepairLLMHistory(messages []output.LLMMessage) []output.LLMMessage {
	return agentloophistory.RepairToolHistory(messages)
}

func newUC(repo *fakeChatRepo, loop agentloopsvc.AgentLoop, llm sendmessage.LLMClient) *sendmessage.UseCase {
	if llm == nil {
		llm = fakeLLM{}
	}
	return sendmessage.NewUseCase(repo, fakeConversationHistory{}, loop, llm, stubAssistantReads{}, nil, nil, nil, nil, turngate.NewService(), sendmessage.Options{
		DefaultModel: "deepseek/deepseek-v4-flash",
		LeaseTimeout: 10 * time.Minute,
		MaxMessages:  50,
	})
}

func baseCmd() sendmessage.Command {
	return sendmessage.Command{
		AccountID:      "acct-1",
		ConversationID: "conv-1",
		Content:        "Hello",
	}
}

func goodConv() chat.Conversation {
	return chat.Conversation{
		ID:        "conv-1",
		CreatedBy: "acct-1",
	}
}

func drainEvents(resp sendmessage.Response) []sendlib.StreamEvent {
	if resp.Events == nil {
		return nil
	}
	var out []sendlib.StreamEvent
	for ev := range resp.Events {
		out = append(out, ev)
	}
	return out
}

// ── tests ─────────────────────────────────────────────────────────────────────

func TestSend_RejectsEmptyContent(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	uc := newUC(repo, &fakeLoop{result: agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}}, nil)

	cmd := baseCmd()
	cmd.Content = "   "
	_, err := uc.Execute(context.Background(), cmd)
	if !errors.Is(err, chat.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestSend_ContextAnalysisDoesNotAddProjectCreationGuidance(t *testing.T) {
	rows := []conversations.Message{
		conversationUser(t, "old", 1, "Build a browser web app"),
		conversationUser(t, "middle", 2, "The audience is designers"),
		conversationUser(t, "new", 3, "Actually make it a mobile app"),
	}
	history := windowConversationHistory{rows: rows}
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	loop := &conversationRecordingLoop{}
	uc := sendmessage.NewUseCase(repo, history, loop, fakeLLM{}, stubAssistantReads{}, nil, nil, nil, nil, turngate.NewService(), sendmessage.Options{
		DefaultModel: "deepseek/deepseek-v4-flash",
		LeaseTimeout: 10 * time.Minute,
		MaxMessages:  2,
	})
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatal(err)
	}
	_ = drainEvents(resp)
	if len(loop.conversation) == 0 {
		t.Fatal("agent loop did not receive a conversation")
	}
	system := loop.conversation[0].Content
	if strings.Contains(system, "Product surface:") {
		t.Fatalf("help prompt must not carry project-creation context: %q", system)
	}
}

func conversationUser(t *testing.T, id string, position int64, text string) conversations.Message {
	t.Helper()
	payload, err := conversations.NewPayload(conversations.UserView{Text: text}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return conversations.Message{ID: id, Type: conversations.TypeUser, Position: &position, Payload: payload}
}

func TestSend_RejectsModelWithoutProviderPrefix(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	uc := newUC(repo, &fakeLoop{result: agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}}, nil)

	cmd := baseCmd()
	cmd.Model = "llama3"
	_, err := uc.Execute(context.Background(), cmd)
	if !errors.Is(err, chat.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid for model without provider prefix", err)
	}
}

func TestSend_ModelProviderUnavailable_DoesNotStartStream(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	llm := &fakeLLMPreflight{err: fmt.Errorf("openai: %w", output.ErrLLMProviderNotConfigured)}
	uc := newUC(repo, &fakeLoop{}, llm)

	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, chat.ErrProviderUnavailable) {
		t.Fatalf("err = %v, want ErrProviderUnavailable", err)
	}
}

func TestSend_PreflightUnknownProvider_MapsToErrInvalid(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	llm := &fakeLLMPreflight{err: fmt.Errorf("routing: %w", output.ErrLLMUnknownProvider)}
	uc := newUC(repo, &fakeLoop{}, llm)

	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, chat.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestSend_CrossOrg_ReturnsNotFound_DoesNotStartStream(t *testing.T) {
	repo := &fakeChatRepo{getErr: chat.ErrNotFound}
	uc := newUC(repo, &fakeLoop{}, nil)

	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if repo.acquireCalls != 0 {
		t.Fatalf("AcquireSendLease called %d times before owner authorization", repo.acquireCalls)
	}
}

func TestSend_NotCreator_ReturnsNotFound_DoesNotStartStream(t *testing.T) {
	conv := goodConv()
	conv.CreatedBy = "someone-else"
	repo := &fakeChatRepo{conv: conv}
	uc := newUC(repo, &fakeLoop{}, nil)

	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if repo.acquireCalls != 0 {
		t.Fatalf("AcquireSendLease called %d times before owner authorization", repo.acquireCalls)
	}
}

func TestSend_Archived_ReturnsNotFound_DoesNotStartStream(t *testing.T) {
	now := time.Now()
	conv := goodConv()
	conv.ArchivedAt = &now
	repo := &fakeChatRepo{conv: conv, leaseResult: chat.LeaseAcquired}
	uc := newUC(repo, &fakeLoop{}, nil)

	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSend_BusyLease_ReturnsErrBusy_DoesNotStartStream(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseBusy}
	uc := newUC(repo, &fakeLoop{}, nil)

	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
}

func TestSend_LeaseNotFound_ReturnsNotFound_DoesNotStartStream(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseNotFound}
	uc := newUC(repo, &fakeLoop{}, nil)

	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSend_PreflightErrors_ReturnNoEvents(t *testing.T) {
	cases := []struct {
		name string
		repo *fakeChatRepo
		llm  sendmessage.LLMClient
		cmd  func(c *sendmessage.Command)
	}{
		{
			name: "invalid model",
			repo: &fakeChatRepo{},
			cmd:  func(c *sendmessage.Command) { c.Model = "no-separator" },
		},
		{
			name: "provider preflight error",
			repo: &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired},
			llm:  &fakeLLMPreflight{err: errors.New("unavailable")},
		},
		{
			name: "conversation not found",
			repo: &fakeChatRepo{getErr: chat.ErrNotFound},
		},
		{
			name: "not creator",
			repo: &fakeChatRepo{conv: chat.Conversation{ID: "conv-1", CreatedBy: "other"}},
		},
		{
			name: "archived",
			repo: func() *fakeChatRepo {
				now := time.Now()
				conv := goodConv()
				conv.ArchivedAt = &now
				return &fakeChatRepo{conv: conv}
			}(),
		},
		{
			name: "lease busy",
			repo: &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseBusy},
		},
		{
			name: "lease not found",
			repo: &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseNotFound},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			uc := newUC(tc.repo, &fakeLoop{}, tc.llm)
			cmd := baseCmd()
			if tc.cmd != nil {
				tc.cmd(&cmd)
			}
			resp, err := uc.Execute(context.Background(), cmd)
			if err == nil {
				t.Fatal("expected preflight error, got nil")
			}
			if len(drainEvents(resp)) != 0 {
				t.Fatalf("case %q: expected no stream events after preflight failure", tc.name)
			}
		})
	}
}

func TestSend_AllModesExposeWebSearchWhenConfigured(t *testing.T) {
	for _, mode := range []string{"agent", "ask", "web", "plan", "simple"} {
		t.Run(mode, func(t *testing.T) {
			repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
			loop := &recordingLoop{}
			uc := sendmessage.NewUseCase(repo, fakeConversationHistory{}, loop, fakeLLM{}, stubAssistantReads{}, nil, nil, stubWebSearch{}, nil, turngate.NewService(), sendmessage.Options{
				DefaultModel: "deepseek/deepseek-v4-flash",
				LeaseTimeout: 10 * time.Minute,
				MaxMessages:  50,
			})

			cmd := baseCmd()
			cmd.Mode = mode
			resp, err := uc.Execute(context.Background(), cmd)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			_ = drainEvents(resp)

			for _, tool := range loop.tools {
				if tool.Schema().Name == websearch.Name {
					return
				}
			}
			t.Fatalf("mode %q did not expose %s; tools=%v", mode, websearch.Name, toolNames(loop.tools))
		})
	}
}

func TestSend_ToolsetIsHelpOnly(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	loop := &recordingLoop{}
	uc := sendmessage.NewUseCase(repo, fakeConversationHistory{}, loop, fakeLLM{}, surfaceAssistantReads{}, helpOnlyWrites{}, disabledPlanTools{}, stubWebSearch{}, nil, turngate.NewService(), sendmessage.Options{
		DefaultModel: "deepseek/deepseek-v4-flash",
		LeaseTimeout: 10 * time.Minute,
		MaxMessages:  50,
	}).WithMCP(stubMCPProvider{}, stubMCPServers{})
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	_ = drainEvents(resp)

	want := map[string]bool{}
	for _, name := range []string{
		"naoki_get_ticket", "naoki_list_tickets", "naoki_list_threads", "naoki_get_thread", "naoki_list_relations", "naoki_list_activity",
		websearch.Name,
		"naoki_ask_user", "naoki_suggest_actions", "naoki_create_ticket", "naoki_start_session", "naoki_list_projects",
		"naoki_connect_github", "naoki_list_github_installations", "naoki_list_github_repositories",
		"naoki_create_project_from_repository", "naoki_list_project_repos", "naoki_link_repo_to_project",
		"naoki_list_mcp_servers", "naoki_configure_mcp_server", "naoki_delete_mcp_server",
		"naoki_link_mcp_server", "naoki_unlink_mcp_server", "naoki_connect_mcp_server",
		"mcp_list_servers", "mcp_list_tools", "mcp_call_tool",
	} {
		want[name] = true
	}
	got := map[string]bool{}
	for _, tool := range loop.tools {
		got[tool.Schema().Name] = true
	}
	if len(got) != len(want) {
		t.Fatalf("tool names = %v, want %v", toolNames(loop.tools), want)
	}
	for name := range want {
		if !got[name] {
			t.Errorf("missing tool %q", name)
		}
	}
	for _, name := range []string{
		"naoki_plan_backlog", "naoki_create_project_from_plan", "naoki_choose_design_style",
		"naoki_search_templates", "naoki_create_agent", "naoki_create_skill", "naoki_create_directive",
		"naoki_update_ticket", "naoki_transition_ticket", "naoki_delete_ticket",
	} {
		if got[name] {
			t.Errorf("help toolset must not expose %q", name)
		}
	}
}

func TestSend_HelpTopicsAreOptionalAndPublic(t *testing.T) {
	note := &memory.PlatformNote{
		ID: "11111111-1111-1111-1111-111111111111", Kind: memory.PlatformFAQ,
		Visibility: memory.VisibilityPublic, Audience: []string{"assistant"}, Title: "How does preview work?", Body: "Preview help.",
	}
	for name, notes := range map[string]fakePlatformNotes{
		"loaded":  {refs: []memory.NoteRef{{ID: note.ID, Kind: "FAQ", Title: note.Title}}, note: note},
		"failure": {err: errors.New("unavailable")},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
			loop := &conversationRecordingLoop{}
			uc := newUC(repo, loop, nil).WithHelpTopics(assistanthelp.NewService(notes), output.Discard)
			resp, err := uc.Execute(context.Background(), baseCmd())
			if err != nil {
				t.Fatal(err)
			}
			_ = drainEvents(resp)
			prompt := loop.conversation[0].Content
			hasBlock := strings.Contains(prompt, "Rosvelt help topics")
			if (name == "loaded") != hasBlock {
				t.Fatalf("help block presence=%v prompt=%q", hasBlock, prompt)
			}
		})
	}
}

func TestSend_HelpToolsOnlyWhenWired(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	loop := &recordingLoop{}
	note := &memory.PlatformNote{ID: "11111111-1111-1111-1111-111111111111", Kind: memory.PlatformFAQ, Visibility: memory.VisibilityPublic, Audience: []string{"assistant"}, Title: "FAQ", Body: "body"}
	uc := newUC(repo, loop, nil).WithHelpTopics(assistanthelp.NewService(fakePlatformNotes{refs: []memory.NoteRef{{ID: note.ID, Kind: "FAQ", Title: note.Title}}, note: note}), output.Discard)
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatal(err)
	}
	_ = drainEvents(resp)
	got := toolNames(loop.tools)
	if !slices.Contains(got, "naoki_help_search") || !slices.Contains(got, "naoki_help_read") {
		t.Fatalf("help tools missing: %v", got)
	}
}

func toolNames(tools []agentloopsvc.Tool) []string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Schema().Name)
	}
	return names
}

func TestSend_AppendFailure_ReturnsError_ReleasesLease(t *testing.T) {
	repo := &fakeChatRepo{
		conv:        goodConv(),
		leaseResult: chat.LeaseAcquired,
		appendErr:   errors.New("db down"),
	}
	uc := newUC(repo, &fakeLoop{}, nil)

	_, err := uc.Execute(context.Background(), baseCmd())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !repo.released {
		t.Fatal("lease must be released when prepareRun fails after acquire")
	}
	if repo.releaseInterrupted {
		t.Fatal("lease must not be interrupted when prepare fails before streaming")
	}
}

func TestSend_Drain_ReleasesLeaseWithoutStreaming(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	uc := newUC(repo, &fakeLoop{result: agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}}, nil)

	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	sendlib.Drain(resp.Events)
	if !repo.released {
		t.Fatal("lease must be released when events are discarded without streaming")
	}
}

func TestSend_ClientDisconnect_CancelsLoopContext(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	loop := &cancelRecordingLoop{}
	uc := newUC(repo, loop, nil)

	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	// Stop at the loop's first frame; the user row's message_committed comes before it.
	for ev := range resp.Events {
		if ev.Kind == sendlib.EventTextDelta {
			break
		}
	}
	if loop.runCtx == nil {
		t.Fatal("expected agent loop to run")
	}
	if loop.runCtx.Err() == nil {
		t.Fatal("run context must be cancelled when the consumer stops draining")
	}
}

func TestSend_DefersLeaseRelease_OnLoopError(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	loop := &fakeLoop{err: errors.New("loop exploded")}
	uc := newUC(repo, loop, nil)

	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	_ = drainEvents(resp)
	if !repo.released {
		t.Fatal("lease must be released even when the agent loop returns an error")
	}
}

func TestSend_HappyPath_ReleasesLeaseAfterDone(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	loop := &fakeLoop{result: agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}}
	uc := newUC(repo, loop, nil)

	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	events := drainEvents(resp)
	if got := tailKinds(events, 3); !equalKinds(got, []sendlib.EventKind{sendlib.EventMessageCommitted, sendlib.EventTurnEnded, sendlib.EventStreamEnd}) {
		t.Fatalf("tail = %v, want message_committed(turn_ended row), turn_ended, stream_end", got)
	}
	if !hasKindBefore(events, sendlib.EventDone, sendlib.EventTurnEnded) {
		t.Fatalf("events = %+v, want done before turn_ended", events)
	}
	if !repo.released {
		t.Fatal("lease must be released after a successful run")
	}
	if repo.releaseInterrupted {
		t.Fatal("lease must not be marked interrupted on clean stop")
	}
}

func TestSend_MidRunError_EmitsTerminalError(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	loop := &fakeLoop{err: errors.New("loop exploded")}
	uc := newUC(repo, loop, nil)

	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	events := drainEvents(resp)
	if len(events) == 0 {
		t.Fatal("expected at least one stream event")
	}
	if last := events[len(events)-1]; last.Kind != sendlib.EventStreamEnd {
		t.Fatalf("last event kind = %v, want stream_end", last.Kind)
	}
	if !hasKindBefore(events, sendlib.EventError, sendlib.EventStreamEnd) {
		t.Fatalf("events = %+v, want error before stream_end", events)
	}
	var ended []sendlib.StreamEvent
	for _, ev := range events {
		if ev.Kind == sendlib.EventTurnEnded {
			ended = append(ended, ev)
		}
	}
	if len(ended) != 1 || ended[0].TurnEnded.Status != "failed" {
		t.Fatalf("turn_ended = %+v, want exactly one with status failed", ended)
	}
}

func TestSend_ProviderNotConfiguredRecordsNotice(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	history := &recordingConversationHistory{}
	loop := &fakeLoop{result: agentloopsvc.RunResult{
		StopReason:  agentloopsvc.StopProviderError,
		ProviderErr: fmt.Errorf("route: %w", output.ErrLLMProviderNotConfigured),
	}}
	uc := sendmessage.NewUseCase(repo, history, loop, fakeLLM{}, stubAssistantReads{}, nil, nil, nil, nil, turngate.NewService(), sendmessage.Options{
		DefaultModel: "deepseek/deepseek-v4-flash", LeaseTimeout: 10 * time.Minute, MaxMessages: 50,
	})
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatal(err)
	}
	_ = drainEvents(resp)
	for _, append := range history.appends {
		for _, message := range append.Messages {
			var event conversations.EventView
			if message.Type == conversations.TypeEvent && message.Payload.DecodeView(&event) == nil && event.Text == "The model for this conversation has no key on this workspace. An admin can add one in Settings → LLM keys or choose another default in Settings → Models." {
				return
			}
		}
	}
	t.Fatalf("notice was not appended: %+v", history.appends)
}

func tailKinds(events []sendlib.StreamEvent, n int) []sendlib.EventKind {
	if len(events) < n {
		n = len(events)
	}
	out := make([]sendlib.EventKind, 0, n)
	for _, ev := range events[len(events)-n:] {
		out = append(out, ev.Kind)
	}
	return out
}

func equalKinds(a, b []sendlib.EventKind) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// hasKindBefore reports whether first appears and precedes the first then.
func hasKindBefore(events []sendlib.StreamEvent, first, then sendlib.EventKind) bool {
	seen := false
	for _, ev := range events {
		switch ev.Kind {
		case first:
			seen = true
		case then:
			return seen
		}
	}
	return false
}

func TestSend_ClientDisconnect_ReleasesLeaseInterrupted(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	uc := newUC(repo, &deltaLoop{}, nil)

	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	count := 0
	for range resp.Events {
		count++
		if count == 1 {
			break
		}
	}
	if !repo.released {
		t.Fatal("lease must be released when the consumer stops draining events")
	}
	if !repo.releaseInterrupted {
		t.Fatal("lease must be marked interrupted when the stream ends before a clean stop")
	}
}

func TestExecute_RejectsOverQuota(t *testing.T) {
	ent := &testutil.MockEntitlementsService{
		CheckWithinQuotaFn: func(context.Context, string) error {
			return billing.LimitReached(billing.FeatureProjects, 1, 2)
		},
	}
	uc := newUC(&fakeChatRepo{conv: goodConv()}, &fakeLoop{}, nil).WithEntitlements(ent)
	ctx := currentorganization.WithContextOrganizationID(context.Background(), "org-1")
	_, err := uc.Execute(ctx, baseCmd())
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("got %v, want ErrLimitReached", err)
	}
}

// Only the conversation's owner may send. The old lease SQL enforced this
// implicitly (type='ASSISTANT' AND created_by=…); the conversations lease is a
// mechanism without authorization, so this check is now the only guard and
// must run before the lease is taken.
func TestSend_NonOwner_ReturnsNotFound_BeforeTakingTheLease(t *testing.T) {
	repo := &fakeChatRepo{conv: chat.Conversation{ID: "conv-1", CreatedBy: "someone-else"}}
	uc := newUC(repo, &fakeLoop{}, nil)

	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound for a non-owner", err)
	}
	if repo.acquireCalls != 0 {
		t.Fatalf("AcquireSendLease called %d times for a non-owner", repo.acquireCalls)
	}
}

func TestSend_UnpricedModelRecordsVisibleNotice(t *testing.T) {
	repo := &fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}
	history := &recordingConversationHistory{}
	loop := &fakeLoop{result: agentloopsvc.RunResult{StopReason: agentloopsvc.StopProviderError, ProviderErr: fmt.Errorf("route: %w", appvars.ErrModelNotPriced)}}
	llm := &fakeLLMPreflight{err: appvars.ErrModelNotPriced}
	uc := sendmessage.NewUseCase(repo, history, loop, llm, stubAssistantReads{}, nil, nil, nil, nil, turngate.NewService(), sendmessage.Options{
		DefaultModel: "deepseek/deepseek-v4.1-flash-maas", LeaseTimeout: 10 * time.Minute, MaxMessages: 50,
	})
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatal(err)
	}
	_ = drainEvents(resp)
	for _, append := range history.appends {
		for _, message := range append.Messages {
			var event conversations.EventView
			if message.Type == conversations.TypeEvent && message.Payload.DecodeView(&event) == nil && strings.Contains(event.Text, "request was not sent") {
				return
			}
		}
	}
	t.Fatalf("pricing notice was not appended: %+v", history.appends)
}
