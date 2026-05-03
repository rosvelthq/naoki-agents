package process_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/tickets/decomposition/process"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// --- fakes ---

type fakeLLM struct {
	resp output.LLMCompleteResult
	err  error
	gotMessages []output.LLMMessage
	gotOpts     output.LLMCompleteOptions
}

func (f *fakeLLM) Complete(_ context.Context, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	f.gotMessages = msgs
	f.gotOpts = opts
	return f.resp, f.err
}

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
func (*fakeTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*fakeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*fakeTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*fakeTickets) RemoveRelation(context.Context, string) error         { panic("unused") }
func (*fakeTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*fakeTickets) ListChildren(context.Context, string) ([]ticket.Relation, error)  { panic("unused") }
func (*fakeTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error)  { panic("unused") }
func (*fakeTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) CreateThread(context.Context, ticket.Thread) (string, error)      { panic("unused") }
func (*fakeTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*fakeTickets) CreateMessage(context.Context, ticket.Message) (string, error) { panic("unused") }
func (*fakeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}

type fakeEvals struct {
	eval *ticket.Evaluation
	err  error
}

func (f *fakeEvals) GetByID(_ context.Context, _ string) (*ticket.Evaluation, error) {
	return f.eval, f.err
}
func (f *fakeEvals) Create(context.Context, ticket.Evaluation) (string, error) { panic("unused") }

// --- helpers ---

func newFixture(t *testing.T, body string, llmErr error) (*process.UseCase, *fakeLLM) {
	t.Helper()
	llm := &fakeLLM{resp: output.LLMCompleteResult{Content: body}, err: llmErr}
	tk := &fakeTickets{ticket: &ticket.Ticket{
		ID:          "tkt-1",
		Name:        "rewrite the auth module",
		Description: "the current auth code is tangled and needs splitting",
	}}
	ev := &fakeEvals{eval: &ticket.Evaluation{
		ID:         "eval-1",
		TicketID:   "tkt-1",
		Verdict:    ticket.VerdictComplex,
		Complexity: ticket.ComplexityComplex,
		Confidence: 80,
		Summary:    "split into auth/session/ui",
		Reasoning:  "three independent surfaces",
	}}
	return process.NewUseCase(llm, tk, ev, process.Config{}), llm
}

func mustExecute(t *testing.T, uc *process.UseCase) process.Result {
	t.Helper()
	res, err := uc.Execute(context.Background(), process.Command{
		JobID:         "job-1",
		TicketID:      "tkt-1",
		EvaluationRef: "eval-1",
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

func TestExecute_TooFewChildren(t *testing.T) {
	body := `{"summary":"s","reasoning":"r","children":[
		{"title":"only one","body":"b"}
	]}`
	uc, _ := newFixture(t, body, nil)
	_, err := uc.Execute(context.Background(), process.Command{
		JobID: "j", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err == nil || !strings.Contains(err.Error(), "outside [2,10]") {
		t.Fatalf("err = %v, want out-of-range", err)
	}
}

func TestExecute_TooManyChildren(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"summary":"s","reasoning":"r","children":[`)
	for i := 0; i < process.MaxChildren+1; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		// Unique titles so the count check trips, not the dup check.
		fmtChild(&sb, i)
	}
	sb.WriteString(`]}`)
	uc, _ := newFixture(t, sb.String(), nil)
	_, err := uc.Execute(context.Background(), process.Command{
		JobID: "j", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err == nil || !strings.Contains(err.Error(), "outside [2,10]") {
		t.Fatalf("err = %v, want out-of-range", err)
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

func TestExecute_NotComplexGuard(t *testing.T) {
	// Stale evaluation slipping through with MEDIUM_OR_LOWER must trip
	// the guard so the worker marks the row Failed without retry.
	llm := &fakeLLM{resp: output.LLMCompleteResult{Content: goldenLLMResponse}}
	tk := &fakeTickets{ticket: &ticket.Ticket{ID: "tkt-1", Name: "n", Description: "d"}}
	ev := &fakeEvals{eval: &ticket.Evaluation{
		ID: "eval-1", TicketID: "tkt-1",
		Verdict: ticket.VerdictMediumOrLower, Confidence: 80,
	}}
	uc := process.NewUseCase(llm, tk, ev, process.Config{})

	_, err := uc.Execute(context.Background(), process.Command{
		JobID: "j", TicketID: "tkt-1", EvaluationRef: "eval-1",
	})
	if err == nil || !strings.Contains(err.Error(), "want COMPLEX") {
		t.Fatalf("err = %v, want COMPLEX-guard error", err)
	}
	if llm.gotMessages != nil {
		t.Errorf("LLM was called despite failing the guard")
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
		{TicketID: "t", EvaluationRef: "e"},        // no JobID
		{JobID: "j", EvaluationRef: "e"},           // no TicketID
		{JobID: "j", TicketID: "t"},                // no EvaluationRef
	}
	for i, c := range cases {
		if _, err := uc.Execute(context.Background(), c); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

// --- payload tests ---

func TestDecodePayload_OK(t *testing.T) {
	p, err := process.DecodePayload([]byte(`{"ticket_id":"t","evaluation_ref":"e"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.TicketID != "t" || p.EvaluationRef != "e" {
		t.Errorf("got %+v", p)
	}
}

func TestDecodePayload_Errors(t *testing.T) {
	cases := []string{
		`not json`,
		`{}`,
		`{"ticket_id":"t"}`,
		`{"evaluation_ref":"e"}`,
	}
	for i, raw := range cases {
		if _, err := process.DecodePayload([]byte(raw)); err == nil {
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
