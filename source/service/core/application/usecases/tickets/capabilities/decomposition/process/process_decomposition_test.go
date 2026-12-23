package process_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/process"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/process/library"
	evalapplib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/apply/library"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/ports/output"
)

// --- fakes ---

type fakeLLM struct {
	resp        output.LLMCompleteResult
	err         error
	gotMessages []output.LLMMessage
	gotOpts     output.LLMCompleteOptions
	gotAttr     llmusage.Attribution
}

type fakeCompleter struct{ llm *fakeLLM }

func (f fakeCompleter) Complete(ctx context.Context, client output.LLMClient, attr llmusage.Attribution, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	f.llm.gotAttr = attr
	return client.Complete(ctx, msgs, opts)
}

func (f *fakeLLM) Complete(_ context.Context, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	f.gotMessages = msgs
	f.gotOpts = opts
	return f.resp, f.err
}

func (f *fakeLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	panic("unused")
}

func (f *fakeLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

type fakeTickets struct {
	ticket *ticket.Ticket
	err    error
}

func (f *fakeTickets) GetByID(_ context.Context, _ string) (*ticket.Ticket, error) {
	return f.ticket, f.err
}

// satisfy the rest of the interface as panics — Execute only calls GetByID.
func (*fakeTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (*fakeTickets) Update(context.Context, ticket.Ticket) error           { panic("unused") }
func (*fakeTickets) Delete(context.Context, string) error                  { panic("unused") }
func (*fakeTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (*fakeTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*fakeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*fakeTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*fakeTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) RemoveRelation(context.Context, string) error                  { panic("unused") }
func (*fakeTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) { panic("unused") }
func (*fakeTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*fakeTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) CreateThread(context.Context, ticket.Thread) (string, error) { panic("unused") }
func (*fakeTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*fakeTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (*fakeTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*fakeTickets) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*fakeTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*fakeTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*fakeTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (*fakeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}
func (*fakeTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

type fakeEvents struct {
	byID map[string]ticketevent.Event
}

func (f *fakeEvents) GetByID(_ context.Context, id string) (*ticketevent.Event, error) {
	if f.byID == nil {
		return nil, nil
	}
	ev, ok := f.byID[id]
	if !ok {
		return nil, nil
	}
	cp := ev
	return &cp, nil
}

func (*fakeEvents) Append(context.Context, ticketevent.Event) (string, error) { panic("unused") }
func (*fakeEvents) LastByKind(context.Context, string, ticketevent.Kind) (*ticketevent.Event, error) {
	panic("unused")
}
func (*fakeEvents) FindExecutedByAttemptID(context.Context, string, string) (*ticketevent.Event, error) {
	panic("unused")
}
func (*fakeEvents) CountByKindSince(context.Context, string, ticketevent.Kind, time.Time) (int, error) {
	panic("unused")
}
func (*fakeEvents) ListByTicket(context.Context, string, int, int) ([]ticketevent.Event, int, error) {
	panic("unused")
}

// --- helpers ---

func newFixture(t *testing.T, body string, llmErr error) (*process.UseCase, *fakeLLM) {
	t.Helper()
	llm := &fakeLLM{resp: output.LLMCompleteResult{Content: body}, err: llmErr}
	tk := &fakeTickets{ticket: &ticket.Ticket{
		ID:          "tkt-1",
		Name:        "rewrite the auth module",
		Description: "the current auth code is tangled and needs splitting",
	}}
	payload, err := json.Marshal(evalapplib.BuildEvaluatedPayload(
		ticket.VerdictDecompose,
		ticket.EffortHeavy,
		90,
		"split auth, session, and UI surfaces",
		"each surface has independent owners",
		nil,
	))
	if err != nil {
		t.Fatal(err)
	}
	events := &fakeEvents{byID: map[string]ticketevent.Event{
		"eval-1": {
			ID: "eval-1", TicketID: "tkt-1", Kind: ticketevent.KindEvaluated, Payload: payload,
		},
	}}
	return process.NewUseCase(llm, fakeCompleter{llm: llm}, broadcastutil.NoopBroadcast, tk, nil, nil, events, nil, process.Config{}), llm
}

func mustExecute(t *testing.T, uc *process.UseCase) process.Response {
	t.Helper()
	res, err := uc.Execute(context.Background(), process.Command{
		JobID: "job-1", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return res
}

const goldenLLMResponse = `Sure, here is the plan:
` + "```json" + `
{
  "summary": "Split into auth, session, and UI surfaces.",
  "reasoning": "Each surface has independent owners and tests.",
  "children": [
    {"title": "Refactor auth handlers", "body": "Move handlers under /auth.", "labels": ["backend"]},
    {"title": "Extract session store", "body": "Pull session storage into its own package.", "labels": ["backend", "tech-debt"]},
    {"title": "Update login UI", "body": "Wire the new endpoints into the login page."}
  ]
}
` + "```"

// --- tests ---

func TestExecute_HappyPath(t *testing.T) {
	uc, llm := newFixture(t, goldenLLMResponse, nil)
	res := mustExecute(t, uc)

	if res.JobID != "job-1" {
		t.Errorf("JobID = %q, want %q", res.JobID, "job-1")
	}
	if res.ParentID != "tkt-1" {
		t.Errorf("ParentID = %q, want %q", res.ParentID, "tkt-1")
	}
	if len(res.Children) != 3 {
		t.Fatalf("len(Children) = %d, want 3", len(res.Children))
	}
	if res.Children[0].Title != "Refactor auth handlers" {
		t.Errorf("Children[0].Title = %q", res.Children[0].Title)
	}
	if res.Children[1].Labels[1] != "tech-debt" {
		t.Errorf("Children[1].Labels = %v", res.Children[1].Labels)
	}
	if res.Summary == "" || res.Reasoning == "" {
		t.Errorf("Summary/Reasoning empty: %+v", res)
	}

	// System prompt + user prompt must both make it to the LLM.
	if len(llm.gotMessages) != 2 {
		t.Fatalf("len(messages) = %d, want 2", len(llm.gotMessages))
	}
	if llm.gotMessages[0].Role != output.LLMRoleSystem {
		t.Errorf("messages[0].Role = %q", llm.gotMessages[0].Role)
	}
	if !strings.Contains(llm.gotMessages[1].Content, "tkt-1") {
		t.Errorf("user prompt missing parent id: %q", llm.gotMessages[1].Content)
	}
	if !strings.Contains(llm.gotMessages[1].Content, "split auth, session, and UI surfaces") {
		t.Errorf("user prompt missing evaluation context: %q", llm.gotMessages[1].Content)
	}
	if got, want := llm.gotAttr, (llmusage.Attribution{
		TurnKind:  llmusage.TurnKindTicketDecomposition,
		PlateKind: llmusage.PlateTicket,
		PlateID:   "tkt-1",
		JobID:     "job-1",
	}); got.TurnKind != want.TurnKind || got.PlateKind != want.PlateKind || got.PlateID != want.PlateID || got.JobID != want.JobID {
		t.Errorf("usage attribution = %+v, want %+v", got, want)
	}
}

func TestExecute_RejectsInteractive(t *testing.T) {
	tk := &fakeTickets{ticket: &ticket.Ticket{
		ID:   "tkt-1",
		Kind: ticket.KindInteractive,
		Name: "session",
	}}
	llm := &fakeLLM{}
	uc := process.NewUseCase(llm, fakeCompleter{llm: llm}, broadcastutil.NoopBroadcast, tk, nil, nil, &fakeEvents{}, nil, process.Config{})
	_, err := uc.Execute(context.Background(), process.Command{
		JobID: "job-1", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err == nil {
		t.Fatal("expected error for interactive ticket")
	}
	if !errors.Is(err, ticket.ErrPipelineNotAllowed) {
		t.Fatalf("got %v, want ErrPipelineNotAllowed", err)
	}
}

func TestExecute_MalformedJSON(t *testing.T) {
	uc, _ := newFixture(t, "I'm not even going to try", nil)
	_, err := uc.Execute(context.Background(), process.Command{
		JobID: "j", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err == nil {
		t.Fatal("expected parse error, got nil")
	}
	if !strings.Contains(err.Error(), "parse decomposition") {
		t.Errorf("err = %v, want parse decomposition error", err)
	}
}

func TestExecute_TooManyChildren(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"summary":"s","reasoning":"r","children":[`)
	for i := 0; i < proclib.MaxChildren+1; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		fmtChild(&sb, i)
	}
	sb.WriteString(`]}`)
	uc, _ := newFixture(t, sb.String(), nil)
	_, err := uc.Execute(context.Background(), process.Command{
		JobID: "j", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err == nil || !strings.Contains(err.Error(), "outside [0,5]") {
		t.Fatalf("err = %v, want out-of-range", err)
	}
}

func TestExecute_EmptyChildrenAllowed(t *testing.T) {
	body := `{"summary":"bounded plan","reasoning":"single pass","children":[]}`
	uc, _ := newFixture(t, body, nil)
	res, err := uc.Execute(context.Background(), process.Command{
		JobID: "j", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Children) != 0 {
		t.Fatalf("len(Children) = %d, want 0", len(res.Children))
	}
}

func TestExecute_DuplicateTitle(t *testing.T) {
	body := `{"summary":"s","reasoning":"r","children":[
		{"title":"same","body":"a"},
		{"title":"same","body":"b"}
	]}`
	uc, _ := newFixture(t, body, nil)
	_, err := uc.Execute(context.Background(), process.Command{
		JobID: "j", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err == nil || !strings.Contains(err.Error(), "duplicate child title") {
		t.Fatalf("err = %v, want duplicate-title error", err)
	}
}

func TestExecute_LLMError(t *testing.T) {
	uc, _ := newFixture(t, "", errors.New("boom"))
	_, err := uc.Execute(context.Background(), process.Command{
		JobID: "j", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err == nil || !strings.Contains(err.Error(), "llm") {
		t.Fatalf("err = %v, want llm error", err)
	}
}

func TestExecute_EmptyCompletion(t *testing.T) {
	uc, _ := newFixture(t, "   \n", nil)
	_, err := uc.Execute(context.Background(), process.Command{
		JobID: "j", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("err = %v, want empty-completion error", err)
	}
}

func TestExecute_MissingFields(t *testing.T) {
	uc, _ := newFixture(t, goldenLLMResponse, nil)
	cases := []process.Command{
		{TicketID: "t", EvaluationRef: "e"}, // no JobID
		{JobID: "j", EvaluationRef: "e"},    // no TicketID
		{JobID: "j", TicketID: "tkt-1"},     // no EvaluationRef
	}
	for i, c := range cases {
		if _, err := uc.Execute(context.Background(), c); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

// --- helpers ---

func fmtChild(sb *strings.Builder, i int) {
	sb.WriteString(`{"title":"child `)
	sb.WriteString(itoa(i))
	sb.WriteString(`","body":"b"}`)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
