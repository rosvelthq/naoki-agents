package hatsu

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime"
)

type fakeTool struct {
	name         string
	active, peak int32
}

func (t *fakeTool) Schema() llm.ToolSchema            { return llm.ToolSchema{Name: t.name} }
func (t *fakeTool) ToHumanString(llm.ToolCall) string { return t.name }
func (t *fakeTool) Execute(context.Context, llm.ToolCall) (agentruntime.ToolOutput, error) {
	n := atomic.AddInt32(&t.active, 1)
	for {
		p := atomic.LoadInt32(&t.peak)
		if n <= p || atomic.CompareAndSwapInt32(&t.peak, p, n) {
			break
		}
	}
	defer atomic.AddInt32(&t.active, -1)
	time.Sleep(20 * time.Millisecond)
	return agentruntime.ToolOutput{Content: "ok"}, nil
}

func TestReadOnlyToolsRespectsConfig(t *testing.T) {
	a, b := &fakeTool{name: "read"}, &fakeTool{name: "write"}
	s := &loopState{cfg: Config{ReadOnlyTools: []string{"read"}}, tools: indexTools([]agentruntime.Tool{a, b}), failures: map[failureKey]int{}}
	s.executeBatch(context.Background(), []llm.ToolCall{{Name: "read"}, {Name: "read"}})
	if atomic.LoadInt32(&a.peak) < 2 {
		t.Fatal("configured read-only tools should run concurrently")
	}
	s.executeBatch(context.Background(), []llm.ToolCall{{Name: "write"}, {Name: "write"}})
	if atomic.LoadInt32(&b.peak) != 1 {
		t.Fatal("tools outside ReadOnlyTools must run serially")
	}
}

type fakeClient struct {
	calls     [][]llm.Message
	responses []llm.SendResponse
}

func (c *fakeClient) SendMessage(_ context.Context, m []llm.Message, _ []llm.ToolSchema, _ llm.SendOptions) (llm.SendResponse, error) {
	c.calls = append(c.calls, append([]llm.Message(nil), m...))
	r := c.responses[0]
	c.responses = c.responses[1:]
	return r, nil
}
func (*fakeClient) Complete(context.Context, []llm.Message, llm.CompleteOptions) (llm.CompleteResult, error) {
	return llm.CompleteResult{}, nil
}
func (*fakeClient) ModelLimits(string) llm.ModelLimits { return llm.ModelLimits{} }

type pinTool struct{}

func (pinTool) Schema() llm.ToolSchema            { return llm.ToolSchema{Name: "pin"} }
func (pinTool) ToHumanString(llm.ToolCall) string { return "pin" }
func (pinTool) Execute(context.Context, llm.ToolCall) (agentruntime.ToolOutput, error) {
	return agentruntime.ToolOutput{Content: strings.Repeat("x", 500)}, nil
}

func TestPinnedToolRespectsConfig(t *testing.T) {
	c := &fakeClient{responses: []llm.SendResponse{{ToolCalls: []llm.ToolCall{{ID: "p", Name: "pin", Arguments: json.RawMessage(`{}`)}}, FinishReason: llm.FinishToolUse}, {Content: "done", FinishReason: llm.FinishStop}}}
	_, err := New(Config{PinnedTool: "pin", CompactionThresholdBytes: 1, KeepRecentToolResults: 0}, nil).Run(context.Background(), agentruntime.Input{Conversation: agentruntime.Conversation{{Role: llm.RoleSystem}}, LLMClient: c, Tools: []agentruntime.Tool{pinTool{}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.calls) != 2 {
		t.Fatalf("calls=%d", len(c.calls))
	}
	for _, m := range c.calls[1] {
		if m.Role == toolResultRole("p") && len(m.Content) != 500 {
			t.Fatalf("pinned result was compacted: %q", m.Content)
		}
	}
}
