package statekeeper

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

type fakeLLM struct {
	mu      sync.Mutex
	reply   string
	usage   output.LLMTokenUsage
	err     error
	block   chan struct{}
	calls   int
	models  []string
	prompts []string
}

func (f *fakeLLM) Complete(ctx context.Context, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return output.LLMCompleteResult{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.models = append(f.models, opts.Model)
	f.prompts = append(f.prompts, msgs[len(msgs)-1].Content)
	return output.LLMCompleteResult{Content: f.reply, Usage: f.usage}, f.err
}

func (f *fakeLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, errors.New("not used")
}

func (f *fakeLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

type fakeHistory struct {
	mu       sync.Mutex
	latest   map[string]conversations.Message
	appended []conversations.Append
	opening  string
	openTurn string
	lists    int
}

func (h *fakeHistory) LatestEvents(_ context.Context, q conversations.LatestEvents) (map[string]conversations.Message, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]conversations.Message{}
	for _, id := range q.ThreadIDs {
		if m, ok := h.latest[id]; ok {
			out[id] = m
		}
	}
	return out, nil
}

func (h *fakeHistory) Append(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
	if err := cmd.Validate(); err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.appended = append(h.appended, cmd)
	if h.latest == nil {
		h.latest = map[string]conversations.Message{}
	}
	h.latest[cmd.ThreadID] = conversations.Message{ThreadID: cmd.ThreadID, Type: cmd.Messages[0].Type, Payload: cmd.Messages[0].Payload}
	return nil, nil
}

func (h *fakeHistory) ThreadState(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
	return conversations.ThreadState{OpenTurnID: h.openTurn}, nil
}

func (h *fakeHistory) List(context.Context, conversations.List) (conversations.Page, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lists++
	if h.opening == "" {
		return conversations.Page{}, nil
	}
	p, _ := conversations.NewPayload(conversations.UserView{Text: h.opening}, nil)
	return conversations.Page{Messages: []conversations.Message{{Type: conversations.TypeUser, Payload: p}}}, nil
}

func (h *fakeHistory) stored(t *testing.T) []conversations.StateView {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []conversations.StateView
	for _, a := range h.appended {
		var v conversations.EventView
		if err := a.Messages[0].Payload.DecodeView(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, *v.State)
	}
	return out
}

func stateMessage(t *testing.T, s conversations.StateView) conversations.Message {
	t.Helper()
	p, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventState, State: &s}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return conversations.Message{Type: conversations.TypeEvent, Payload: p}
}

type ticketStore struct {
	mu      sync.Mutex
	tk      ticket.Ticket
	updates int
}

func (s *ticketStore) repo() *testutil.MockTicketRepository {
	return &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if id != s.tk.ID {
				return nil, nil
			}
			c := s.tk
			return &c, nil
		},
		UpdateFn: func(_ context.Context, t ticket.Ticket) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.tk = t
			s.updates++
			return nil
		},
	}
}

func reply(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return "```json\n" + string(b) + "\n```"
}

func turn() interfaces.SessionStateTurn {
	return interfaces.SessionStateTurn{
		OrganizationID: "org-1", TicketID: "tk-1", ThreadID: "th-1", TurnID: "turn-6", Model: "turn/model",
		StopReason:   "DONE",
		UserMessage:  "Fix the login redirect",
		FinalMessage: "Fixed the redirect in auth.ts.",
		ToolCalls: []interfaces.SessionStateToolCall{
			{Name: "read_file", Preview: "src/auth.ts"},
			{Name: "edit_file", Preview: "src/auth.ts"},
			{Name: "edit_file", Preview: "src/auth.ts"},
			{Name: "shell_run", Preview: "curl -H 'Authorization: Bearer abc123def456ghi' https://api"},
		},
		PersistNote: "committed abc to naoki/exec/tk-1",
	}
}

func newTestService(llm *fakeLLM, h *fakeHistory, tickets *ticketStore, model string) *service {
	svc := newService(Deps{Completer: agentloop.NewMeteredCompleter(nil, nil, nil), LLM: llm, History: h, Tickets: tickets.repo(), Model: model})
	svc.locks = &keyedLocks{}
	return svc
}

func TestUserPromptCarriesTheTurnMaskedAndBounded(t *testing.T) {
	in := turn()
	in.FinalMessage = strings.Repeat("x", maxFinalRunes+500)
	for i := 0; i < maxToolLines+10; i++ {
		in.ToolCalls = append(in.ToolCalls, interfaces.SessionStateToolCall{Name: "read_file", Preview: "f" + strings.Repeat("y", i)})
	}
	prev := &conversations.StateView{Summary: "Earlier work", Pending: []string{"deploy"}}
	got := userPrompt(prev, in)

	for _, want := range []string{
		`"summary":"Earlier work"`, "Fix the login redirect", "read_file: src/auth.ts",
		"committed abc to naoki/exec/tk-1", "How the turn ended:\nDONE", "… and",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt misses %q", want)
		}
	}
	if strings.Count(got, "edit_file: src/auth.ts") != 1 {
		t.Error("consecutive repeated calls must collapse into one line")
	}
	if strings.Contains(got, "abc123def456ghi") {
		t.Error("a bearer token in a tool preview must be masked before the model sees it")
	}
	if strings.Contains(got, strings.Repeat("x", maxFinalRunes)) {
		t.Error("the final reply must be clipped")
	}
	if !strings.Contains(userPrompt(nil, in), "Previous state:\nnone") {
		t.Error("a first turn says there is no previous state")
	}
}

func TestParseStateCutsJSONAndEnforcesCaps(t *testing.T) {
	long := strings.Repeat("word ", 300)
	got, err := parseState("Here you go:\n" + reply(t, map[string]any{
		"title":       "## " + strings.Repeat("T", 80),
		"summary":     "  Fixing   the\nlogin.  " + long,
		"done":        []string{"a", "", "A", "b", "c", "d", "e", "f"},
		"pending":     []string{"- " + strings.Repeat("p", 200)},
		"decisions":   []string{"use cookies"},
		"triedFailed": nil,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(got.Title)); n > conversations.MaxStateTitleRunes || strings.HasPrefix(got.Title, "#") {
		t.Errorf("title = %q (%d runes)", got.Title, n)
	}
	if n := len([]rune(got.Summary)); n > conversations.MaxStateSummaryRunes || !strings.HasPrefix(got.Summary, "Fixing the login.") {
		t.Errorf("summary = %q… (%d runes)", got.Summary[:30], n)
	}
	if strings.Join(got.Done, ",") != "a,b,c,d,e" {
		t.Errorf("done = %v, want empties and repeats dropped, capped at 5", got.Done)
	}
	if len(got.Pending) != 1 || len([]rune(got.Pending[0])) > conversations.MaxStateItemRunes || strings.HasPrefix(got.Pending[0], "-") {
		t.Errorf("pending = %v", got.Pending)
	}
	payload, _ := conversations.NewPayload(conversations.EventView{Kind: conversations.EventState, State: &got}, nil)
	if err := (conversations.NewMessage{Type: conversations.TypeEvent, Payload: payload}).Validate(); err != nil {
		t.Fatalf("a parsed state must always be a valid event: %v", err)
	}

	for name, bad := range map[string]string{
		"not json":   "I could not do it.",
		"no summary": `{"title":"x","summary":"  "}`,
	} {
		if _, err := parseState(bad); !errors.Is(err, errRefused) {
			t.Errorf("%s: want refusal, got %v", name, err)
		}
	}
}

func TestParseStateMasksSecretsAndRefusesWhatSurvivesTheMask(t *testing.T) {
	got, err := parseState(reply(t, map[string]any{
		"summary": "Wired the API with token=ghp_abcdefghijklmnopqrstuvwxyz0123",
		"pending": []string{"rotate password: hunter2hunter2"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	all := got.Summary + strings.Join(got.Pending, " ")
	if strings.Contains(all, "ghp_") || strings.Contains(all, "hunter2") {
		t.Fatalf("secrets must be masked before storing: %+v", got)
	}

	// The mask is clipped in half by the summary limit: what is left still
	// reads as a secret pair, and the keeper refuses rather than store it.
	_, err = parseState(reply(t, map[string]any{
		"summary": strings.Repeat("x", conversations.MaxStateSummaryRunes-14) + " password: hunter2hunter2",
	}))
	if !errors.Is(err, errRefused) {
		t.Fatalf("want refusal when something sensitive remains, got %v", err)
	}
}

func TestKeepStoresStateAndUpdatesAnAutomaticTicket(t *testing.T) {
	llm := &fakeLLM{reply: `{"title":"Fix login redirect","summary":"The login now returns to the page you came from.","done":["redirect fixed"],"pending":["deploy to stage"]}`}
	h := &fakeHistory{openTurn: "turn-7", latest: map[string]conversations.Message{
		"th-1": stateMessage(t, conversations.StateView{Title: "Login bug", Summary: "Looking at the login."}),
	}}
	tickets := &ticketStore{tk: ticket.Ticket{ID: "tk-1", OrganizationID: "org-1", Name: "Login bug", Description: "Looking at the login."}}
	svc := newTestService(llm, h, tickets, "gemini/gemini-3.8-flash")

	if err := svc.keep(context.Background(), turn()); err != nil {
		t.Fatal(err)
	}
	if llm.calls != 1 || llm.models[0] != "gemini/gemini-3.8-flash" {
		t.Fatalf("calls=%d models=%v, want one call on the keeper model", llm.calls, llm.models)
	}
	if !strings.Contains(llm.prompts[0], `"summary":"Looking at the login."`) {
		t.Error("the previous state must reach the model")
	}
	stored := h.stored(t)
	if len(stored) != 1 || stored[0].Title != "Fix login redirect" || stored[0].Pending[0] != "deploy to stage" {
		t.Fatalf("stored = %+v", stored)
	}
	if h.appended[0].OrganizationID != "org-1" || h.appended[0].ThreadID != "th-1" {
		t.Errorf("state stored on %s/%s, want the session's CHAT thread", h.appended[0].OrganizationID, h.appended[0].ThreadID)
	}
	if id := h.appended[0].Messages[0].TurnID; id == nil || *id != "turn-7" {
		t.Errorf("state row turn = %v, want the thread's open turn", id)
	}
	if stored[0].TurnID != "turn-6" {
		t.Errorf("state names turn %q, want the turn it summarizes (turn-6), not the open one", stored[0].TurnID)
	}
	if tickets.tk.Name != "Fix login redirect" || tickets.tk.Description != "The login now returns to the page you came from." {
		t.Fatalf("ticket = %q / %q: name and description were the keeper's, so they follow it", tickets.tk.Name, tickets.tk.Description)
	}
}

func TestKeepFallsBackToTheTurnModel(t *testing.T) {
	llm := &fakeLLM{reply: `{"summary":"s"}`}
	tickets := &ticketStore{tk: ticket.Ticket{ID: "tk-1", OrganizationID: "org-1", Name: "New session"}}
	svc := newTestService(llm, &fakeHistory{}, tickets, "")
	if err := svc.keep(context.Background(), turn()); err != nil {
		t.Fatal(err)
	}
	if llm.models[0] != "turn/model" {
		t.Fatalf("model = %q, want the turn's", llm.models[0])
	}
}

func TestKeepTitleOnlyWhileTheNameIsAutomatic(t *testing.T) {
	cases := []struct {
		name, current, description, opening string
		prev                                *conversations.StateView
		wantName, wantDescription           bool
	}{
		{name: "server default", current: "New session", description: "Interactive workspace session", wantName: true, wantDescription: true},
		{name: "client placeholder", current: "Untitled", description: "", wantName: true, wantDescription: true},
		{name: "date label", current: "October 7, 2026", description: "", wantName: true, wantDescription: true},
		{name: "spanish date label", current: "7 de octubre de 2026", description: "", wantName: true, wantDescription: true},
		{name: "named after the opening message", current: "Add dark mode to the…", description: "Add dark mode to the settings page",
			opening: "Add dark mode to the settings page", wantName: true, wantDescription: true},
		{name: "keeper's previous title", current: "Dark mode", description: "Adding dark mode.",
			prev: &conversations.StateView{Title: "Dark mode", Summary: "Adding dark mode."}, wantName: true, wantDescription: true},
		{name: "a person renamed it", current: "Q4 theming", description: "Adding dark mode.",
			prev: &conversations.StateView{Title: "Dark mode", Summary: "Adding dark mode."}, wantName: false, wantDescription: true},
		{name: "a plan was written into the ticket", current: "Dark mode", description: "Goal: dark mode. Scope: settings. Verify: toggle persists.",
			prev: &conversations.StateView{Title: "Dark mode", Summary: "Adding dark mode."}, wantName: true, wantDescription: false},
		{name: "date-looking words are not a date", current: "May release notes", description: "", wantName: false, wantDescription: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := &fakeHistory{opening: c.opening}
			if c.prev != nil {
				h.latest = map[string]conversations.Message{"th-1": stateMessage(t, *c.prev)}
			}
			llm := &fakeLLM{reply: `{"title":"Dark mode toggle","summary":"Dark mode works on settings."}`}
			tickets := &ticketStore{tk: ticket.Ticket{ID: "tk-1", OrganizationID: "org-1", Name: c.current, Description: c.description}}
			if err := newTestService(llm, h, tickets, "m").keep(context.Background(), turn()); err != nil {
				t.Fatal(err)
			}
			if got := tickets.tk.Name == "Dark mode toggle"; got != c.wantName {
				t.Errorf("name %q → %q: renamed=%v, want %v", c.current, tickets.tk.Name, got, c.wantName)
			}
			if got := tickets.tk.Description == "Dark mode works on settings."; got != c.wantDescription {
				t.Errorf("description %q → %q: replaced=%v, want %v", c.description, tickets.tk.Description, got, c.wantDescription)
			}
		})
	}
}

func TestKeepRefusesAndLeavesEverythingAlone(t *testing.T) {
	for name, llm := range map[string]*fakeLLM{
		"model error": {err: errors.New("provider down")},
		"bad reply":   {reply: "sorry"},
	} {
		t.Run(name, func(t *testing.T) {
			h := &fakeHistory{}
			tickets := &ticketStore{tk: ticket.Ticket{ID: "tk-1", OrganizationID: "org-1", Name: "New session"}}
			if err := newTestService(llm, h, tickets, "m").keep(context.Background(), turn()); err == nil {
				t.Fatal("want an error")
			}
			if len(h.appended) != 0 || tickets.updates != 0 {
				t.Fatalf("appended=%d updates=%d, want nothing written", len(h.appended), tickets.updates)
			}
		})
	}
}

func TestKeepRefusesATicketOfAnotherOrganization(t *testing.T) {
	llm := &fakeLLM{reply: `{"summary":"s"}`}
	tickets := &ticketStore{tk: ticket.Ticket{ID: "tk-1", OrganizationID: "org-2", Name: "New session"}}
	if err := newTestService(llm, &fakeHistory{}, tickets, "m").keep(context.Background(), turn()); err == nil {
		t.Fatal("want an error")
	}
	if tickets.updates != 0 {
		t.Fatal("a ticket of another organization must not be touched")
	}
}

// Keep returns at once even while the model hangs; the failure is only
// logged; runs of one thread are serialized in arrival order.
func TestKeepIsAsyncNeverFailsAndRunsInOrder(t *testing.T) {
	llm := &fakeLLM{reply: `{"summary":"first"}`, block: make(chan struct{})}
	h := &fakeHistory{}
	tickets := &ticketStore{tk: ticket.Ticket{ID: "tk-1", OrganizationID: "org-1", Name: "New session"}}
	svc := newTestService(llm, h, tickets, "m")
	results := make(chan error, 2)
	svc.done = func(err error) { results <- err }
	// The service is built per request scope: the next turn's keeper is
	// another instance, and the order must hold across them.
	next := newTestService(llm, h, tickets, "m")
	next.locks = svc.locks
	next.done = svc.done

	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	svc.Keep(ctx, turn())
	next.Keep(ctx, turn())
	cancel() // the turn's context ending must not cancel the keeper
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("Keep blocked the caller for %s", elapsed)
	}
	select {
	case err := <-results:
		t.Fatalf("finished before the model answered: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(llm.block)
	for range 2 {
		select {
		case err := <-results:
			if err != nil {
				t.Fatalf("run failed: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("keeper never finished")
		}
	}
	if !strings.Contains(llm.prompts[1], `"summary":"first"`) {
		t.Fatal("the second run must read the state the first one stored")
	}
	if len(svc.locks.keys) != 0 {
		t.Fatal("a finished thread must leave no lock behind")
	}

	// A failing model is logged, never surfaced.
	failing := newTestService(&fakeLLM{err: errors.New("down")}, &fakeHistory{}, tickets, "m")
	failing.done = func(err error) { results <- err }
	failing.Keep(context.Background(), turn())
	if err := <-results; err == nil {
		t.Fatal("the run's error must reach the log")
	}

	// Without the ids there is nothing to keep.
	svc.Keep(context.Background(), interfaces.SessionStateTurn{})
	select {
	case <-results:
		t.Fatal("a turn without ids must not schedule a run")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestKeepTimesOut(t *testing.T) {
	llm := &fakeLLM{block: make(chan struct{})}
	svc := newService(Deps{Completer: agentloop.NewMeteredCompleter(nil, nil, nil), LLM: llm, History: &fakeHistory{}, Tickets: (&ticketStore{}).repo(), Model: "m", Timeout: 20 * time.Millisecond})
	svc.locks = &keyedLocks{}
	results := make(chan error, 1)
	svc.done = func(err error) { results <- err }
	svc.Keep(context.Background(), turn())
	select {
	case err := <-results:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want deadline exceeded", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the timeout did not bound the run")
	}
	if len(svc.locks.keys) != 0 {
		t.Fatal("a finished thread must leave no lock behind")
	}
}
