package send_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/memory/memorytest"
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
