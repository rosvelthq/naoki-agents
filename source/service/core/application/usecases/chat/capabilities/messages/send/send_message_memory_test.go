package send_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/memorytools"
	"naokiagents/service/core/application/services/memory/memoryuse"
	"naokiagents/service/core/application/services/memory/usermemory"
	"naokiagents/service/core/domain/chat"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

type promptAndToolsLoop struct {
	system string
	tools  []string
}

func (l *promptAndToolsLoop) Run(_ context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	if len(in.Conversation) > 0 {
		l.system = in.Conversation[0].Content
	}
	for _, tool := range in.Tools {
		l.tools = append(l.tools, tool.Schema().Name)
	}
	return agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}, nil
}

type recordingLogger struct{ entries []domainlog.Writable }

func (l *recordingLogger) Log(e domainlog.Writable) { l.entries = append(l.entries, e) }

func (l *recordingLogger) With(func(domainlog.Unknown) domainlog.Unknown) output.Logger { return l }

type assistantMemory struct {
	index       []memory.NoteRef
	notes       map[string]memory.OrgNote
	recordCalls int
	applyCalls  int
	recorded    []string
	recordErr   error
}

func (m *assistantMemory) Load(context.Context, interfaces.AgentMemoryRequest) (interfaces.AgentMemory, error) {
	return interfaces.AgentMemory{Org: m.index}, nil
}

func (m *assistantMemory) Read(_ context.Context, _ interfaces.AssistantMemoryScope, id string) (*memory.OrgNote, error) {
	note, ok := m.notes[id]
	if !ok {
		return nil, memory.ErrNoteNotFound
	}
	return &note, nil
}

func (m *assistantMemory) Tools(scope interfaces.AssistantMemoryScope, uses interfaces.MemoryUseCollector) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{memorytools.NewReadFunc(func(ctx context.Context, id string) (*memory.OrgNote, error) {
		return m.Read(ctx, scope, id)
	}, uses.Use)}
}

func (*assistantMemory) NewUseCollector() interfaces.MemoryUseCollector {
	return memoryuse.NewCollector()
}

func (m *assistantMemory) RecordUse(_ context.Context, _ string, ids []string) error {
	m.recordCalls++
	m.recorded = append([]string(nil), ids...)
	if len(ids) > 0 {
		m.applyCalls++
	}
	return m.recordErr
}

type assistantMemoryLoop struct {
	id     string
	system *string
}

func (l assistantMemoryLoop) Run(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	if l.system != nil && len(in.Conversation) > 0 {
		*l.system = in.Conversation[0].Content
	}
	for _, tool := range in.Tools {
		if tool.Schema().Name != memorytools.ReadName {
			continue
		}
		arguments, err := json.Marshal(map[string]string{"id": l.id})
		if err != nil {
			return agentloopsvc.RunResult{}, err
		}
		_, err = tool.Execute(ctx, output.LLMToolCall{Name: memorytools.ReadName, Arguments: arguments})
		return agentloopsvc.RunResult{StopReason: agentloopsvc.StopDone}, err
	}
	return agentloopsvc.RunResult{}, errors.New("memory_read was not registered")
}

func runAssistantTurn(t *testing.T, users *memorytest.UserNotes, logger *recordingLogger) *promptAndToolsLoop {
	t.Helper()
	loop := &promptAndToolsLoop{}
	uc := newUC(&fakeChatRepo{conv: goodConv(), leaseResult: chat.LeaseAcquired}, loop, nil)
	if users != nil {
		var l output.Logger
		if logger != nil {
			l = logger
		}
		uc.WithMemory(usermemory.NewService(users), l)
	}
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatal(err)
	}
	_ = drainEvents(resp)
	if loop.system == "" {
		t.Fatal("the loop received no system prompt")
	}
	return loop
}

func has(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

func TestSendWithoutMemoryIsUnchanged(t *testing.T) {
	loop := runAssistantTurn(t, nil, nil)
	if strings.Contains(loop.system, "naoki_remember_preference") || strings.Contains(loop.system, "How to talk to this person") {
		t.Fatalf("memory leaked into the prompt without memory wired:\n%s", loop.system)
	}
	if has(loop.tools, "naoki_remember_preference") {
		t.Fatal("remember tool without memory wired")
	}
}

func TestSendWithMemoryAddsTheRuleAndTheTool(t *testing.T) {
	loop := runAssistantTurn(t, memorytest.NewUserNotes(), nil)
	if !strings.Contains(loop.system, "naoki_ask_user (kind=confirm)") {
		t.Fatalf("rule missing:\n%s", loop.system)
	}
	if strings.Contains(loop.system, "How to talk to this person") {
		t.Fatal("a block was rendered for a person with no saved preferences")
	}
	if !has(loop.tools, "naoki_remember_preference") {
		t.Fatalf("tools = %v", loop.tools)
	}
}

func TestSendRendersThePersonsPreferences(t *testing.T) {
	users := memorytest.NewUserNotes()
	ctx := context.Background()
	if err := users.UpsertProfile(ctx, baseCmd().AccountID, memory.KeyTechnicalLevel, "NON_TECHNICAL", memory.UserOriginUser); err != nil {
		t.Fatal(err)
	}
	if _, err := users.AddNote(ctx, "someone-else", "Call me Sir", memory.UserOriginUser); err != nil {
		t.Fatal(err)
	}
	loop := runAssistantTurn(t, users, nil)
	if !strings.Contains(loop.system, "How to talk to this person") || !strings.Contains(loop.system, "not technical") {
		t.Fatalf("block missing:\n%s", loop.system)
	}
	if strings.Contains(loop.system, "Call me Sir") {
		t.Fatal("another account's note reached the prompt")
	}
}

func TestSendGoesOnWhenThePreferencesFailToLoad(t *testing.T) {
	users := memorytest.NewUserNotes()
	users.Err = errors.New("database down")
	logger := &recordingLogger{}
	loop := runAssistantTurn(t, users, logger)
	if strings.Contains(loop.system, "How to talk to this person") {
		t.Fatal("block rendered from a failed load")
	}
	if len(logger.entries) != 1 {
		t.Fatalf("log entries = %+v", logger.entries)
	}
}

func TestSendRecordsAssistantMemoryReadOnceAtTurnEnd(t *testing.T) {
	id := memorytest.ID(600)
	mem := &assistantMemory{
		index: []memory.NoteRef{{ID: id, Title: "Run tests"}},
		notes: map[string]memory.OrgNote{id: {ID: id, Title: "Run tests", Body: "go test ./..."}},
	}
	var system string
	loop := assistantMemoryLoop{id: id, system: &system}
	uc := newUC(&fakeChatRepo{conv: chat.Conversation{ID: "conv-1", CreatedBy: "acct-1", OrganizationID: "org-1"}, leaseResult: chat.LeaseAcquired}, loop, nil)
	uc.WithOrganizationMemory(mem, nil)
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatal(err)
	}
	_ = drainEvents(resp)
	if mem.recordCalls != 1 || mem.applyCalls != 1 || len(mem.recorded) != 1 || mem.recorded[0] != id {
		t.Fatalf("record calls=%d apply calls=%d ids=%v", mem.recordCalls, mem.applyCalls, mem.recorded)
	}
	if !strings.Contains(system, "["+id+"] Run tests") || !strings.Contains(system, "memory_read") {
		t.Fatalf("memory index missing from prompt:\n%s", system)
	}
}

func TestSendSkipsAssistantMemoryCounterBatchWithoutARead(t *testing.T) {
	mem := &assistantMemory{index: []memory.NoteRef{{ID: memorytest.ID(602), Title: "Indexed only"}}}
	loop := &promptAndToolsLoop{}
	uc := newUC(&fakeChatRepo{conv: chat.Conversation{ID: "conv-1", CreatedBy: "acct-1", OrganizationID: "org-1"}, leaseResult: chat.LeaseAcquired}, loop, nil)
	uc.WithOrganizationMemory(mem, nil)
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatal(err)
	}
	_ = drainEvents(resp)
	if mem.recordCalls != 1 || mem.applyCalls != 0 || len(mem.recorded) != 0 {
		t.Fatalf("record calls=%d apply calls=%d ids=%v", mem.recordCalls, mem.applyCalls, mem.recorded)
	}
}

func TestSendLogsAssistantMemoryCounterFailure(t *testing.T) {
	id := memorytest.ID(601)
	mem := &assistantMemory{
		notes:     map[string]memory.OrgNote{id: {ID: id, Title: "Run tests", Body: "go test ./..."}},
		recordErr: errors.New("database unavailable"),
	}
	logger := &recordingLogger{}
	uc := newUC(&fakeChatRepo{conv: chat.Conversation{ID: "conv-1", CreatedBy: "acct-1", OrganizationID: "org-1"}, leaseResult: chat.LeaseAcquired}, assistantMemoryLoop{id: id}, nil)
	uc.WithOrganizationMemory(mem, logger)
	resp, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatal(err)
	}
	_ = drainEvents(resp)
	if mem.recordCalls != 1 {
		t.Fatalf("record calls=%d", mem.recordCalls)
	}
	if len(logger.entries) != 1 {
		t.Fatalf("warn entries=%d", len(logger.entries))
	}
}
