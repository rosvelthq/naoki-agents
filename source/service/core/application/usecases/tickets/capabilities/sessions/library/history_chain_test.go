package library_test

import (
	"strings"
	"testing"

	agentloophistory "naokiagents/service/core/application/services/agentloop/history"
	"naokiagents/service/core/application/usecases/testutil"
	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func TestExtendPreparedHistoryForAfterTurn(t *testing.T) {
	t.Parallel()

	base := []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: "sys"},
		{Role: output.LLMRoleUser, Content: "hi"},
		{Role: output.LLMRoleAssistant, Content: "hello"},
	}
	claimed := []ticket.SessionInbound{
		{Content: "follow up"},
		{Content: "  "}, // blank → attachment placeholder
	}

	got := sendlib.ExtendPreparedHistoryForAfterTurn(base, claimed)
	if len(got) != 5 {
		t.Fatalf("len = %d, want 5", len(got))
	}
	if got[3].Role != output.LLMRoleUser || got[3].Content != "follow up" {
		t.Fatalf("got[3] = %+v", got[3])
	}
	if got[4].Content != "(attachment)" {
		t.Fatalf("got[4].Content = %q", got[4].Content)
	}
	if got[0].Content != "sys" || got[2].Content != "hello" {
		t.Fatalf("base prefix mutated: %+v", got[:3])
	}

	unchanged := sendlib.ExtendPreparedHistoryForAfterTurn(base, nil)
	if len(unchanged) != len(base) {
		t.Fatalf("nil claimed should leave history len=%d, got %d", len(base), len(unchanged))
	}
}

func TestInboundRowsHaveAttachments(t *testing.T) {
	t.Parallel()
	if sendlib.InboundRowsHaveAttachments(nil) {
		t.Fatal("nil rows")
	}
	if sendlib.InboundRowsHaveAttachments([]ticket.SessionInbound{{Content: "x"}}) {
		t.Fatal("text-only")
	}
	if !sendlib.InboundRowsHaveAttachments([]ticket.SessionInbound{
		{Content: "x", AttachmentIDs: []string{"a"}},
	}) {
		t.Fatal("expected attachments")
	}
}

func TestCompactPreparedHistory_KeepsSystemAndTruncates(t *testing.T) {
	t.Parallel()

	sys := output.LLMMessage{Role: output.LLMRoleSystem, Content: "sys"}
	history := []output.LLMMessage{sys}
	for i := 0; i < 40; i++ {
		history = append(history,
			output.LLMMessage{Role: output.LLMRoleUser, Content: strings.Repeat("u", 200)},
			output.LLMMessage{Role: output.LLMRoleAssistant, Content: strings.Repeat("a", 200)},
		)
	}
	// Tiny budget forces drop of older pairs; system must remain first.
	conversations := &testutil.MockConversationHistory{RepairFn: agentloophistory.RepairToolHistory}
	got := sendlib.CompactPreparedHistory(history, 50, conversations)
	if len(got) == 0 || got[0].Role != output.LLMRoleSystem || got[0].Content != "sys" {
		t.Fatalf("system not preserved: %+v", got)
	}
	if len(got) >= len(history) {
		t.Fatalf("expected truncation, len %d -> %d", len(history), len(got))
	}
}

func TestInsertPreparedHistoryBeforeTrailingUser(t *testing.T) {
	t.Parallel()

	base := []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: "sys"},
		{Role: output.LLMRoleUser, Content: "old steer"},
		{Role: output.LLMRoleAssistant, Content: "ack"},
		{Role: output.LLMRoleUser, Content: "new send"},
	}
	claimed := []ticket.SessionInbound{
		{Content: "stranded A"},
		{Content: "stranded B"},
	}
	got := sendlib.InsertPreparedHistoryBeforeTrailingUser(base, claimed)
	if len(got) != 6 {
		t.Fatalf("len = %d, want 6: %+v", len(got), got)
	}
	want := []string{"sys", "old steer", "ack", "stranded A", "stranded B", "new send"}
	for i, w := range want {
		if got[i].Content != w {
			t.Fatalf("got[%d].Content = %q, want %q", i, got[i].Content, w)
		}
	}

	noUser := []output.LLMMessage{{Role: output.LLMRoleSystem, Content: "sys"}}
	appended := sendlib.InsertPreparedHistoryBeforeTrailingUser(noUser, claimed)
	if len(appended) != 3 || appended[1].Content != "stranded A" {
		t.Fatalf("no trailing user: %+v", appended)
	}
}
