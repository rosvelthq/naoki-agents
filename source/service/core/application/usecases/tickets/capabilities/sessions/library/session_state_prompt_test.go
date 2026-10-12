package library

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

func TestSessionStatePromptOrdersAndBoundsTheBlock(t *testing.T) {
	got := SessionStatePrompt(&conversations.StateView{
		Title:       "Login",
		Summary:     "Fixing the login redirect.",
		Done:        []string{"redirect fixed"},
		Pending:     []string{"deploy to stage", "ask about SSO"},
		Decisions:   []string{"keep cookies"},
		TriedFailed: []string{"magic links"},
	})
	want := "## Where this session stands\nFixing the login redirect.\n" +
		"Pending: deploy to stage; ask about SSO\nDecisions: keep cookies\nTried and failed: magic links\nDone: redirect fixed\n"
	if !strings.HasPrefix(got, want) || !strings.HasSuffix(got, sessionStateFooter) {
		t.Fatalf("block =\n%s", got)
	}
	if SessionStatePrompt(nil) != "" || SessionStatePrompt(&conversations.StateView{Summary: " "}) != "" {
		t.Fatal("no state, no block")
	}

	// Multibyte text at every limit still fits in 1 KB, cut on a rune.
	item := strings.Repeat("é", conversations.MaxStateItemRunes)
	five := []string{item, item, item, item, item}
	huge := SessionStatePrompt(&conversations.StateView{
		Summary: strings.Repeat("ñ", conversations.MaxStateSummaryRunes),
		Done:    five, Pending: five, Decisions: five, TriedFailed: five,
	})
	if len(huge) > MaxSessionStateBytes || !utf8.ValidString(huge) {
		t.Fatalf("block is %d bytes (valid=%v), want ≤ %d", len(huge), utf8.ValidString(huge), MaxSessionStateBytes)
	}
	if !strings.Contains(huge, "ñ…") {
		t.Fatal("an oversized summary is cut with an ellipsis")
	}

	// Lines that do not fit are skipped, the ones after them may still fit.
	fits := SessionStatePrompt(&conversations.StateView{
		Summary: strings.Repeat("s", 600), Pending: five, Done: []string{"shipped"},
	})
	if strings.Contains(fits, "Pending:") || !strings.Contains(fits, "Done: shipped") || len(fits) > MaxSessionStateBytes {
		t.Fatalf("block =\n%s", fits)
	}
}

func stateRowFor(t *testing.T, s conversations.StateView) conversations.Message {
	t.Helper()
	p, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventState, State: &s}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return conversations.Message{Type: conversations.TypeEvent, Payload: p}
}

func TestPrepareHistoryInjectsWhereTheSessionStands(t *testing.T) {
	var asked conversations.LatestEvents
	history := &testutil.MockConversationHistory{
		LatestFn: func(_ context.Context, q conversations.LatestEvents) (map[string]conversations.Message, error) {
			asked = q
			return map[string]conversations.Message{
				"chat-1": stateRowFor(t, conversations.StateView{Summary: "Dark mode is half done.", Pending: []string{"settings page"}}),
			}, nil
		},
	}
	r := Runtime{Conversations: history, MaxMessages: 50}
	chat := "chat-1"
	tk := &ticket.Ticket{ID: "tk-1", OrganizationID: "org-1"}
	got, err := r.PrepareHistory(context.Background(), "acct-1", "m", tk, &ticket.SessionState{ChatThreadID: &chat})
	if err != nil {
		t.Fatal(err)
	}
	system := got.History[0].Content
	if !strings.Contains(system, "## Where this session stands\nDark mode is half done.\nPending: settings page") {
		t.Fatalf("system prompt misses the state:\n%s", system)
	}
	if asked.OrganizationID != "org-1" || len(asked.ThreadIDs) != 1 || asked.ThreadIDs[0] != "chat-1" || asked.Kind != conversations.EventState {
		t.Fatalf("asked = %+v, want the ticket's org and its CHAT thread", asked)
	}

	// No state yet, or a failed read: the turn goes on without the block.
	for name, fn := range map[string]func(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error){
		"none": func(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error) {
			return nil, nil
		},
		"failed": func(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error) {
			return nil, errors.New("down")
		},
	} {
		history.LatestFn = fn
		got, err := r.PrepareHistory(context.Background(), "acct-1", "m", tk, &ticket.SessionState{ChatThreadID: &chat})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(got.History[0].Content, "Where this session stands") {
			t.Fatalf("%s: block without a state", name)
		}
	}
}

func TestSessionPromptNoLongerAsksTheAgentToKeepTheSummary(t *testing.T) {
	if strings.Contains(SystemPrompt, "naoki_refresh_session_summary") {
		t.Fatal("the session prompt still points at the removed summary tool")
	}
}
