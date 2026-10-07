package threadprompt_test

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/threadprompt"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

type history struct {
	rows  []conversations.Message
	state conversations.ThreadState
}

func (h history) Tail(context.Context, conversations.Tail) ([]conversations.Message, error) {
	return nil, nil
}
func (h history) List(_ context.Context, q conversations.List) (conversations.Page, error) {
	start := 0
	for start < len(h.rows) && h.rows[start].Position != nil && *h.rows[start].Position <= q.AfterPosition {
		start++
	}
	end := min(start+q.Limit, len(h.rows))
	p := conversations.Page{Messages: h.rows[start:end]}
	if end < len(h.rows) {
		p.Next = *h.rows[end-1].Position
	}
	return p, nil
}
func (history) LatestEvents(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error) {
	return nil, nil
}

func (h history) ThreadState(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
	return h.state, nil
}
func (history) GetMessage(context.Context, conversations.GetMessage) (conversations.Message, error) {
	return conversations.Message{}, conversations.ErrNotFound
}
func (history) Append(context.Context, conversations.Append) ([]conversations.Message, error) {
	return nil, nil
}
func (history) BuildLLMHistory(context.Context, []conversations.Message, interfaces.HistoryOptions) ([]output.LLMMessage, error) {
	return nil, nil
}
func (history) RepairLLMHistory(messages []output.LLMMessage) []output.LLMMessage { return messages }

// Turn 300 of a long PLAN MODE thread: the message that set the mode is far
// outside the tail, and the rules still reach the system prompt.
func TestApplyInjectsThePlanRulesWhateverTheTail(t *testing.T) {
	pos := int64(1)
	payload, err := conversations.NewPayload(conversations.UserView{Text: "Build it"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := history{
		state: conversations.ThreadState{Mode: threadprompt.ModePlan},
		rows:  []conversations.Message{{ID: "first", Type: conversations.TypeUser, Position: &pos, Payload: payload}},
	}
	state, err := threadprompt.Load(context.Background(), h, "org", "thread", []conversations.Message{{ID: "turn-300"}})
	if err != nil {
		t.Fatal(err)
	}
	prompt := threadprompt.Apply("system", state)
	if !strings.Contains(prompt, "## Thread mode\nPLAN MODE.") || !strings.Contains(prompt, "naoki_update_ticket") {
		t.Fatalf("prompt = %q, want the plan rules", prompt)
	}
	if strings.Contains(prompt, "## Opening directives") {
		t.Fatalf("prompt = %q, no directives to reinject", prompt)
	}
}

func TestApplyIgnoresUnknownOrDefaultMode(t *testing.T) {
	for _, mode := range []string{"", "yolo"} {
		if got := threadprompt.Apply("system", threadprompt.State{Mode: mode}); got != "system" {
			t.Fatalf("mode %q: prompt = %q, want untouched", mode, got)
		}
	}
	if got := threadprompt.Apply("system", threadprompt.State{Mode: threadprompt.ModeDefault}); got != "system" {
		t.Fatalf("default mode: prompt = %q, want untouched", got)
	}
	if threadprompt.KnownMode("yolo") || !threadprompt.KnownMode(threadprompt.ModePlan) || !threadprompt.KnownMode(threadprompt.ModeDefault) {
		t.Fatal("KnownMode disagrees with the injected modes")
	}
}

// /v1 transition: the opening <naoki-directives> block is reinjected when the
// first message has left the tail, without the message's visible text.
func TestLoadReinjectsOpeningDirectivesOutsideTail(t *testing.T) {
	pos := int64(1)
	payload, err := conversations.NewPayload(conversations.UserView{Text: "<naoki-directives>greet in one line</naoki-directives>\nBuild it"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := history{rows: []conversations.Message{{ID: "first", Type: conversations.TypeUser, Position: &pos, Payload: payload}}}
	state, err := threadprompt.Load(context.Background(), h, "org", "thread", []conversations.Message{{ID: "turn-300"}})
	if err != nil {
		t.Fatal(err)
	}
	prompt := threadprompt.Apply("system", state)
	if !strings.Contains(prompt, "## Opening directives\n<naoki-directives>greet in one line</naoki-directives>") || strings.Contains(prompt, "Build it") {
		t.Fatalf("prompt = %q", prompt)
	}
}

func TestLoadDoesNotRepeatOpeningDirectivesInsideTail(t *testing.T) {
	pos := int64(1)
	payload, _ := conversations.NewPayload(conversations.UserView{Text: "<naoki-directives>x</naoki-directives>"}, nil)
	row := conversations.Message{ID: "first", Type: conversations.TypeUser, Position: &pos, Payload: payload}
	state, err := threadprompt.Load(context.Background(), history{rows: []conversations.Message{row}}, "org", "thread", []conversations.Message{row})
	if err != nil {
		t.Fatal(err)
	}
	if state.OpeningDirectives != "" {
		t.Fatalf("opening directives = %q", state.OpeningDirectives)
	}
}
