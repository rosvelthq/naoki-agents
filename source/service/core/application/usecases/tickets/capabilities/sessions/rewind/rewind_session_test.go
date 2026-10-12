package rewind_test

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

const (
	org     = "o-1"
	me      = "a-me"
	other   = "a-other"
	tkt     = "t-1"
	chatID  = "chat-1"
	oldSHA  = "1111111111111111111111111111111111111111"
	lastSHA = "2222222222222222222222222222222222222222"
)

// fakeConv is the conversations service in memory, lineage included: a fork
// sees its parent's rows up to the cut, then its own, numbered on from it.
type fakeConv struct {
	threads  map[string]*fakeThread
	order    []string
	archived map[string]bool
	n        int
}

type fakeThread struct {
	parent string
	at     int64
	rows   []conversations.Message
}

func newConv() *fakeConv {
	return &fakeConv{threads: map[string]*fakeThread{chatID: {}}, archived: map[string]bool{}}
}

func (f *fakeConv) id(prefix string) string {
	f.n++
	return prefix + "-" + strconv.Itoa(f.n)
}

// history is the thread's line, oldest first.
func (f *fakeConv) history(id string) []conversations.Message {
	th := f.threads[id]
	var out []conversations.Message
	if th.parent != "" {
		for _, m := range f.history(th.parent) {
			if *m.Position <= th.at {
				out = append(out, m)
			}
		}
	}
	out = append(out, th.rows...)
	return out
}

func (f *fakeConv) next(id string) int64 {
	th := f.threads[id]
	if n := len(th.rows); n > 0 {
		return *th.rows[n-1].Position + 1
	}
	return th.at + 1
}

func (f *fakeConv) put(thread string, m conversations.Message) conversations.Message {
	pos := f.next(thread)
	m.OrganizationID, m.ThreadID, m.Position = org, thread, &pos
	if m.ID == "" {
		m.ID = f.id("m")
	}
	f.threads[thread].rows = append(f.threads[thread].rows, m)
	return m
}

func (f *fakeConv) GetMessage(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
	for _, th := range f.threads {
		for _, m := range th.rows {
			if m.ID == q.MessageID && m.OrganizationID == q.OrganizationID {
				return m, nil
			}
		}
	}
	return conversations.Message{}, conversations.ErrNotFound
}

func (f *fakeConv) List(_ context.Context, q conversations.List) (conversations.Page, error) {
	var out []conversations.Message
	for _, m := range f.history(q.ThreadID) {
		if *m.Position > q.AfterPosition && len(out) < q.Limit {
			out = append(out, m)
		}
	}
	return conversations.Page{Messages: out}, nil
}

func (f *fakeConv) LatestEvents(_ context.Context, q conversations.LatestEvents) (map[string]conversations.Message, error) {
	out := make(map[string]conversations.Message)
	for _, tid := range q.ThreadIDs {
		var best conversations.Message
		var bestPos int64 = -1
		for _, m := range f.history(tid) {
			if m.Type != conversations.TypeEvent {
				continue
			}
			var v conversations.EventView
			if m.Payload.DecodeView(&v) != nil || v.Kind != q.Kind || v.State == nil {
				continue
			}
			if *m.Position > bestPos {
				bestPos = *m.Position
				best = m
			}
		}
		if bestPos >= 0 {
			out[tid] = best
		}
	}
	return out, nil
}

func (f *fakeConv) Tail(_ context.Context, q conversations.Tail) ([]conversations.Message, error) {
	h := f.history(q.ThreadID)
	var out []conversations.Message
	for i := len(h) - 1; i >= 0 && len(out) < q.MaxRows; i-- {
		if q.BeforePosition > 0 && *h[i].Position >= q.BeforePosition {
			continue
		}
		out = append(out, h[i])
	}
	sort.Slice(out, func(a, b int) bool { return *out[a].Position < *out[b].Position })
	return out, nil
}

func (f *fakeConv) ThreadState(_ context.Context, q conversations.GetThread) (conversations.ThreadState, error) {
	var st conversations.ThreadState
	h := f.history(q.ThreadID)
	for _, m := range h {
		if m.Type == conversations.TypeUser {
			st.OpenTurnID = m.ID
		}
	}
	if st.OpenTurnID == "" {
		return st, nil
	}
	for _, m := range h {
		if v, ok := view(m); ok && v.Kind == conversations.EventTurnEnded && m.TurnID != nil && *m.TurnID == st.OpenTurnID {
			return st, nil
		}
	}
	st.RunningTurnID = st.OpenTurnID
	return st, nil
}

func (f *fakeConv) Append(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
	var out []conversations.Message
	for _, row := range cmd.Messages {
		if err := row.Validate(); err != nil {
			return nil, err
		}
		out = append(out, f.put(cmd.ThreadID, conversations.Message{ID: row.ID, Type: row.Type, AccountID: row.AccountID, TurnID: row.TurnID, Payload: row.Payload}))
	}
	return out, nil
}

func (f *fakeConv) ForkThread(_ context.Context, cmd conversations.ForkThread) (conversations.Thread, error) {
	if err := cmd.Validate(); err != nil {
		return conversations.Thread{}, err
	}
	if _, ok := f.threads[cmd.ThreadID]; !ok {
		return conversations.Thread{}, conversations.ErrNotFound
	}
	id := f.id("fork")
	f.threads[id] = &fakeThread{parent: cmd.ThreadID, at: cmd.AtPosition}
	f.order = append(f.order, id)
	at := cmd.AtPosition
	p, _ := conversations.NewPayload(conversations.EventView{Kind: conversations.EventForked, ToThreadID: id, AtPosition: &at}, nil)
	f.put(cmd.ThreadID, conversations.Message{Type: conversations.TypeEvent, Payload: p})
	parent := cmd.ThreadID
	return conversations.Thread{OrganizationID: org, ID: id, Type: conversations.ThreadChat, ForkedFromThreadID: &parent, ForkedAtPosition: &at}, nil
}

func (f *fakeConv) UpdateThread(_ context.Context, cmd conversations.UpdateThread) (conversations.Thread, error) {
	if cmd.Archived != nil {
		f.archived[cmd.ThreadID] = *cmd.Archived
	}
	return conversations.Thread{ID: cmd.ThreadID}, nil
}

func view(m conversations.Message) (conversations.EventView, bool) {
	var v conversations.EventView
	if m.Type != conversations.TypeEvent || m.Payload.DecodeView(&v) != nil {
		return v, false
	}
	return v, true
}

// conversation writers.

func (f *fakeConv) user(t *testing.T, thread, account, text string) conversations.Message {
	t.Helper()
	p, err := conversations.NewPayload(conversations.UserView{Text: text}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f.put(thread, conversations.Message{Type: conversations.TypeUser, AccountID: &account, Payload: p})
}

func (f *fakeConv) assistant(t *testing.T, thread, turn string, ask bool) conversations.Message {
	t.Helper()
	v := conversations.AssistantView{Text: "ok"}
	if ask {
		v.Calls = []conversations.CallView{{ID: "ask-1", Name: "naoki_ask_user", Preview: "?", Interaction: &conversations.Interaction{Kind: "confirm", Question: "sure?"}}}
	}
	p, err := conversations.NewPayload(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f.put(thread, conversations.Message{Type: conversations.TypeAssistant, TurnID: &turn, Payload: p})
}

func (f *fakeConv) state(t *testing.T, thread, title string) conversations.Message {
	t.Helper()
	p, err := conversations.NewPayload(conversations.EventView{
		Kind: conversations.EventState, State: &conversations.StateView{Title: title},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f.put(thread, conversations.Message{Type: conversations.TypeEvent, Payload: p})
}

func (f *fakeConv) ended(t *testing.T, thread, turn, sha string) conversations.Message {
	t.Helper()
	v := conversations.EventView{Kind: conversations.EventTurnEnded, Status: conversations.TurnCompleted}
	if sha != "" {
		v.HeadSHA, v.Branch = sha, "naoki/exec/t-1/1"
	}
	p, err := conversations.NewPayload(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f.put(thread, conversations.Message{Type: conversations.TypeEvent, TurnID: &turn, Payload: p})
}

// turn writes a whole turn: the user message, an answer, its turn_ended.
func (f *fakeConv) turn(t *testing.T, thread, account, text, sha string) conversations.Message {
	t.Helper()
	u := f.user(t, thread, account, text)
	f.assistant(t, thread, u.ID, false)
	f.ended(t, thread, u.ID, sha)
	return u
}

type fakeRestorer struct {
	reqs []interfaces.SessionCodeRestoreRequest
	res  interfaces.SessionCodeRestoreResult
	err  error
}

func (r *fakeRestorer) RestoreCode(_ context.Context, req interfaces.SessionCodeRestoreRequest) (interfaces.SessionCodeRestoreResult, error) {
	r.reqs = append(r.reqs, req)
	return r.res, r.err
}

// world is one session: its ticket, its state (chat thread + send lease) and
// its conversation.
type world struct {
	conv     *fakeConv
	restorer *fakeRestorer
	tickets  *testutil.MockTicketRepository
	state    *testutil.MockSessionStateRepository
	ticket   ticket.Ticket
	chat     string
	lease    string
	busy     bool
	inbound  []ticket.SessionInbound
	switches []string
	released []string
}

func newWorld() *world {
	w := &world{
		conv: newConv(), restorer: &fakeRestorer{res: interfaces.SessionCodeRestoreResult{Restored: true}}, chat: chatID,
		ticket: ticket.Ticket{ID: tkt, OrganizationID: org, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress},
	}
	w.tickets = &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id != tkt {
				return nil, nil
			}
			tk := w.ticket
			return &tk, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			if tk.ID == tkt {
				w.ticket = tk
			}
			return nil
		},
	}
	w.state = &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, id string) (*ticket.SessionState, error) {
			chat := w.chat
			return &ticket.SessionState{OrganizationID: org, TicketID: id, ChatThreadID: &chat}, nil
		},
		AcquireSendLeaseFn: func(_ context.Context, _, _, leaseID string, _ time.Duration) (ticket.SessionLeaseAcquireResult, error) {
			if w.busy {
				return ticket.SessionLeaseBusy, nil
			}
			w.lease = leaseID
			return ticket.SessionLeaseAcquired, nil
		},
		ReleaseSendLeaseFn: func(_ context.Context, _, leaseID string) error {
			w.released = append(w.released, leaseID)
			return nil
		},
		ListInboundPendingFn: func(context.Context, string) ([]ticket.SessionInbound, error) { return w.inbound, nil },
		SwitchChatThreadFn: func(_ context.Context, _, from, to, leaseID string) (bool, error) {
			if from != w.chat || leaseID != w.lease {
				return false, nil
			}
			w.switches = append(w.switches, from+"->"+to)
			w.chat = to
			return true, nil
		},
	}
	return w
}

func (w *world) rewind(threadID, messageID string) (rewind.Response, error) {
	uc := rewind.NewUseCase(w.tickets, &testutil.MockTicketMemberRepository{}, w.state, w.conv, w.restorer, rewind.Options{})
	return uc.Execute(context.Background(), rewind.Command{AccountID: me, TicketID: tkt, ThreadID: threadID, MessageID: messageID})
}

func (w *world) restore(threadID, turnID string) (rewind.Response, error) {
	uc := rewind.NewUseCase(w.tickets, &testutil.MockTicketMemberRepository{}, w.state, w.conv, w.restorer, rewind.Options{})
	return uc.Restore(context.Background(), rewind.RestoreCommand{AccountID: me, TicketID: tkt, ThreadID: threadID, TurnID: turnID})
}

func (w *world) forkedEvents(thread string) []conversations.EventView {
	var out []conversations.EventView
	for _, m := range w.conv.threads[thread].rows {
		if v, ok := view(m); ok && v.Kind == conversations.EventForked {
			out = append(out, v)
		}
	}
	return out
}

func TestRewind_RestoresAutomaticTicketTitle(t *testing.T) {
	w := newWorld()
	w.conv.turn(t, chatID, me, "add a login page", oldSHA)
	w.conv.state(t, chatID, "Login page")
	m := w.conv.turn(t, chatID, me, "make the header blue", lastSHA)
	w.conv.state(t, chatID, "Blue header")
	w.ticket.Name = "Blue header"

	resp, err := w.rewind(chatID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if w.ticket.Name != "Login page" {
		t.Fatalf("name = %q, want the first turn's state title", w.ticket.Name)
	}
	if resp.ThreadID == "" {
		t.Fatal("expected a fork")
	}
}

func TestRewind_LeavesAManualTicketTitle(t *testing.T) {
	w := newWorld()
	w.conv.turn(t, chatID, me, "add a login page", oldSHA)
	w.conv.state(t, chatID, "Login page")
	m := w.conv.turn(t, chatID, me, "make the header blue", lastSHA)
	w.conv.state(t, chatID, "Blue header")
	w.ticket.Name = "Q4 theming"

	if _, err := w.rewind(chatID, m.ID); err != nil {
		t.Fatal(err)
	}
	if w.ticket.Name != "Q4 theming" {
		t.Fatalf("name = %q, want the manual title untouched", w.ticket.Name)
	}
}

func TestRewind_ForksBeforeTheMessageAndRestoresTheLastCheckpoint(t *testing.T) {
	w := newWorld()
	w.conv.turn(t, chatID, me, "add a login page", oldSHA)                                                            // 1..3
	m := w.conv.turn(t, chatID, me, "  now make the whole\nheader blue and also rename every button please", lastSHA) // 4..6

	resp, err := w.rewind(chatID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ForkedFromThreadID != chatID || resp.ForkedAtPosition != 3 || resp.ThreadID == "" || resp.ThreadID == chatID {
		t.Fatalf("resp = %+v", resp)
	}
	if resp.DraftText != "  now make the whole\nheader blue and also rename every button please" {
		t.Fatalf("draft = %q, want the message text as written", resp.DraftText)
	}
	// The code goes back to where the turn before the message ended.
	if !resp.CodeRestored || resp.RestoredSHA != oldSHA || resp.CodeNote != "" {
		t.Fatalf("code = %v %q %q", resp.CodeRestored, resp.RestoredSHA, resp.CodeNote)
	}
	if len(w.restorer.reqs) != 1 || w.restorer.reqs[0].SHA != oldSHA || w.restorer.reqs[0].TicketID != tkt ||
		w.restorer.reqs[0].Message != "Restore to before: «now make the whole header blue and also rename every button»" {
		t.Fatalf("restore requests = %+v", w.restorer.reqs)
	}
	// The session now talks in the fork, whose history stops before the message.
	if len(w.switches) != 1 || w.chat != resp.ThreadID {
		t.Fatalf("switches = %v, chat = %s", w.switches, w.chat)
	}
	if h := w.conv.history(resp.ThreadID); len(h) != 3 || *h[len(h)-1].Position != 3 {
		t.Fatalf("fork history = %d rows", len(h))
	}
	// Traceable both ways: the old thread names the fork and the cut.
	ev := w.forkedEvents(chatID)
	if len(ev) != 1 || ev[0].ToThreadID != resp.ThreadID || *ev[0].AtPosition != 3 {
		t.Fatalf("forked events = %+v", ev)
	}
	if len(w.released) != 1 || w.released[0] != w.lease {
		t.Fatalf("lease released = %v, want the rewind's own", w.released)
	}
}

func TestRewind_WithoutACheckpointRewindsOnlyTheConversation(t *testing.T) {
	t.Run("first message", func(t *testing.T) {
		w := newWorld()
		m := w.conv.turn(t, chatID, me, "hola", lastSHA)
		resp, err := w.rewind(chatID, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if resp.ForkedAtPosition != 0 || resp.CodeRestored || resp.RestoredSHA != "" || resp.CodeNote == "" || len(w.restorer.reqs) != 0 {
			t.Fatalf("resp = %+v, restores %v", resp, w.restorer.reqs)
		}
		if h := w.conv.history(resp.ThreadID); len(h) != 0 {
			t.Fatalf("fork at 0 must start empty, has %d rows", len(h))
		}
	})
	t.Run("turn before S1", func(t *testing.T) {
		w := newWorld()
		w.conv.turn(t, chatID, me, "older", oldSHA)
		w.conv.turn(t, chatID, me, "pre-S1", "") // the newest turn_ended has no head: no point
		m := w.conv.turn(t, chatID, me, "undo me", lastSHA)
		resp, err := w.rewind(chatID, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if resp.CodeRestored || resp.CodeNote == "" || len(w.restorer.reqs) != 0 || resp.ForkedAtPosition != 6 {
			t.Fatalf("resp = %+v; an older checkpoint must not stand in for the missing one", resp)
		}
	})
	t.Run("restore fails", func(t *testing.T) {
		w := newWorld()
		w.conv.turn(t, chatID, me, "one", oldSHA)
		m := w.conv.turn(t, chatID, me, "two", lastSHA)
		w.restorer.res = interfaces.SessionCodeRestoreResult{Note: "Could not fetch the commit, so only the conversation was rewound."}
		resp, err := w.rewind(chatID, m.ID)
		if err != nil || resp.CodeRestored || resp.RestoredSHA != "" || !strings.Contains(resp.CodeNote, "fetch") || w.chat != resp.ThreadID {
			t.Fatalf("resp = %+v, %v: the conversation must rewind anyway", resp, err)
		}
		w.restorer.err, w.restorer.res = errors.New("boom"), interfaces.SessionCodeRestoreResult{}
		m2 := w.conv.user(t, w.chat, me, "three")
		w.conv.ended(t, w.chat, m2.ID, lastSHA)
		next := w.conv.user(t, w.chat, me, "four")
		w.conv.ended(t, w.chat, next.ID, "")
		resp, err = w.rewind(w.chat, next.ID)
		if err != nil || resp.CodeRestored || resp.CodeNote == "" || strings.Contains(resp.CodeNote, "boom") {
			t.Fatalf("resp = %+v, %v", resp, err)
		}
	})
}

// After a rewind the session's line spans the old thread up to the cut: the
// checkpoint and the message can each live on either side of it, and rows the
// old thread got after the cut are no longer in the line.
func TestRewind_ReadsTheLineAcrossEarlierRewinds(t *testing.T) {
	w := newWorld()
	w.conv.turn(t, chatID, me, "one", oldSHA)              // 1..3
	two := w.conv.turn(t, chatID, me, "two", lastSHA)      // 4..6
	dropped := w.conv.turn(t, chatID, me, "three", oldSHA) // 7..9
	first, err := w.rewind(chatID, dropped.ID)
	if err != nil || first.ForkedAtPosition != 6 || first.RestoredSHA != lastSHA {
		t.Fatalf("first rewind = %+v, %v", first, err)
	}
	child := first.ThreadID
	four := w.conv.turn(t, child, me, "four", "") // 7..9 in the child

	// The old thread is read-only now: it is not the session's conversation.
	if _, err := w.rewind(chatID, two.ID); !errors.Is(err, conversations.ErrNotFound) {
		t.Fatalf("rewind on the replaced thread: %v, want not found", err)
	}
	// A message the old thread got after the cut is not in the line.
	if _, err := w.rewind(child, dropped.ID); !errors.Is(err, conversations.ErrNotFound) {
		t.Fatalf("message past the cut: %v, want not found", err)
	}
	// The child's own message: the checkpoint is the parent's turn_ended at 6.
	resp, err := w.rewind(child, four.ID)
	if err != nil || resp.ForkedFromThreadID != child || resp.ForkedAtPosition != 6 || resp.RestoredSHA != lastSHA {
		t.Fatalf("rewind in the child = %+v, %v", resp, err)
	}
	// A message from before the first cut, reached through the line.
	resp, err = w.rewind(resp.ThreadID, two.ID)
	if err != nil || resp.ForkedAtPosition != 3 || resp.RestoredSHA != oldSHA || resp.DraftText != "two" {
		t.Fatalf("rewind into the ancestor = %+v, %v", resp, err)
	}
}

func TestRewind_RefusesWhileBusy(t *testing.T) {
	setup := func(t *testing.T) (*world, conversations.Message) {
		w := newWorld()
		w.conv.turn(t, chatID, me, "one", oldSHA)
		return w, w.conv.turn(t, chatID, me, "two", lastSHA)
	}
	t.Run("turn running (lease taken)", func(t *testing.T) {
		w, m := setup(t)
		w.busy = true
		if _, err := w.rewind(chatID, m.ID); !errors.Is(err, ticket.ErrBusy) {
			t.Fatalf("err = %v", err)
		}
		if len(w.conv.order) != 0 || len(w.released) != 0 {
			t.Fatalf("forks %v, releases %v: nothing must happen", w.conv.order, w.released)
		}
	})
	t.Run("queued message", func(t *testing.T) {
		w, m := setup(t)
		w.inbound = []ticket.SessionInbound{{ID: "in-1"}}
		if _, err := w.rewind(chatID, m.ID); !errors.Is(err, ticket.ErrBusy) {
			t.Fatalf("err = %v", err)
		}
		if len(w.conv.order) != 0 || len(w.released) != 1 {
			t.Fatalf("forks %v, releases %v: refuse and give the lease back", w.conv.order, w.released)
		}
	})
	t.Run("pending ask after the cut does not block", func(t *testing.T) {
		w, m := setup(t)
		u := w.conv.user(t, chatID, me, "three")
		w.conv.assistant(t, chatID, u.ID, true)
		w.conv.ended(t, chatID, u.ID, lastSHA)
		if _, err := w.rewind(chatID, m.ID); err != nil {
			t.Fatalf("err = %v: the ask belongs to the undone part", err)
		}
		if len(w.conv.order) != 1 || len(w.released) != 1 {
			t.Fatalf("forks %v, releases %v: one fork, lease given back", w.conv.order, w.released)
		}
	})
	t.Run("session moved under the lease", func(t *testing.T) {
		w, m := setup(t)
		w.state.SwitchChatThreadFn = func(context.Context, string, string, string, string) (bool, error) { return false, nil }
		if _, err := w.rewind(chatID, m.ID); !errors.Is(err, ticket.ErrBusy) {
			t.Fatalf("err = %v", err)
		}
		if len(w.conv.order) != 1 || !w.conv.archived[w.conv.order[0]] || len(w.restorer.reqs) != 0 {
			t.Fatalf("the orphan fork must be archived and the code left alone: forks %v archived %v", w.conv.order, w.conv.archived)
		}
	})
}

func TestRewind_TargetMustBeYourUserMessageInThisSession(t *testing.T) {
	w := newWorld()
	u := w.conv.turn(t, chatID, me, "one", oldSHA)
	theirs := w.conv.turn(t, chatID, other, "theirs", lastSHA)
	answer := w.conv.assistant(t, chatID, theirs.ID, false)

	if _, err := w.rewind(chatID, answer.ID); !errors.Is(err, ticket.ErrNotUserMessage) {
		t.Fatalf("assistant row: %v, want ErrNotUserMessage", err)
	}
	if _, err := w.rewind(chatID, theirs.ID); !errors.Is(err, conversations.ErrNotFound) {
		t.Fatalf("another user's message: %v, want not found", err)
	}
	if _, err := w.rewind(chatID, "nope"); !errors.Is(err, conversations.ErrNotFound) {
		t.Fatalf("unknown message: %v, want not found", err)
	}
	// A message of another organization's thread: the lookup is org-scoped.
	w.conv.threads["foreign"] = &fakeThread{}
	foreign := w.conv.user(t, "foreign", me, "x")
	w.conv.threads["foreign"].rows[0].OrganizationID = "o-2"
	if _, err := w.rewind(chatID, foreign.ID); !errors.Is(err, conversations.ErrNotFound) {
		t.Fatalf("foreign message: %v, want not found", err)
	}
	// Another organization's session: its ticket does not resolve here.
	uc := rewind.NewUseCase(w.tickets, &testutil.MockTicketMemberRepository{}, w.state, w.conv, w.restorer, rewind.Options{})
	if _, err := uc.Execute(context.Background(), rewind.Command{AccountID: me, TicketID: "t-elsewhere", ThreadID: chatID, MessageID: u.ID}); !errors.Is(err, ticket.ErrNotFound) {
		t.Fatalf("foreign ticket: %v, want ticket not found", err)
	}
	if len(w.conv.order) != 0 || w.lease != "" {
		t.Fatalf("refusals must not fork (%v) or take the lease (%q)", w.conv.order, w.lease)
	}
}

// A message injected mid-turn cuts that turn in half: the fork must not
// inherit it as running, or the app would lock its composer forever.
func TestRewind_EndsATurnTheCutLeavesOpen(t *testing.T) {
	w := newWorld()
	w.conv.turn(t, chatID, me, "one", oldSHA)
	opener := w.conv.user(t, chatID, me, "two")
	w.conv.assistant(t, chatID, opener.ID, false)
	injected := w.conv.user(t, chatID, me, "also this")
	w.conv.assistant(t, chatID, opener.ID, false)
	w.conv.ended(t, chatID, opener.ID, lastSHA)

	resp, err := w.rewind(chatID, injected.ID)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := w.conv.ThreadState(context.Background(), conversations.GetThread{OrganizationID: org, ThreadID: resp.ThreadID})
	if st.RunningTurnID != "" {
		t.Fatalf("fork state = %+v, want no running turn", st)
	}
	rows := w.conv.threads[resp.ThreadID].rows
	if v, ok := view(rows[len(rows)-1]); len(rows) != 1 || !ok || v.Kind != conversations.EventTurnEnded || v.StopReason != rewind.StopReasonRewound || *rows[0].TurnID != opener.ID {
		t.Fatalf("fork rows = %+v", rows)
	}
	if resp.RestoredSHA != oldSHA {
		t.Fatalf("checkpoint = %q, want the last turn_ended before the message", resp.RestoredSHA)
	}
}

func TestRestore_ForksAtTheTurnEndedAndRestoresItsHead(t *testing.T) {
	w := newWorld()
	one := w.conv.turn(t, chatID, me, "one", oldSHA) // 1..3
	w.conv.state(t, chatID, "After one")             // 4: deliberately after turn_ended
	w.conv.turn(t, chatID, me, "two", lastSHA)       // 5..7

	resp, err := w.restore(chatID, one.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ForkedFromThreadID != chatID || resp.ForkedAtPosition != 3 || resp.ThreadID == "" || resp.DraftText != "" {
		t.Fatalf("resp = %+v", resp)
	}
	if !resp.CodeRestored || resp.RestoredSHA != oldSHA || resp.CodeNote != "" {
		t.Fatalf("code = %v %q %q", resp.CodeRestored, resp.RestoredSHA, resp.CodeNote)
	}
	if len(w.restorer.reqs) != 1 || w.restorer.reqs[0].SHA != oldSHA || w.restorer.reqs[0].TicketID != tkt ||
		w.restorer.reqs[0].Message != "Restore an earlier version" {
		t.Fatalf("restore requests = %+v", w.restorer.reqs)
	}
	if h := w.conv.history(resp.ThreadID); len(h) != 3 || *h[len(h)-1].Position != 3 {
		t.Fatalf("fork history = %+v, want rows through turn_ended only", h)
	}
}

func TestRestore_LatestFinishedTurnStillForks(t *testing.T) {
	w := newWorld()
	latest := w.conv.turn(t, chatID, me, "latest", lastSHA)

	resp, err := w.restore(chatID, latest.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ForkedAtPosition != 3 || resp.ThreadID == "" || w.chat != resp.ThreadID || !resp.CodeRestored || resp.RestoredSHA != lastSHA {
		t.Fatalf("resp = %+v, chat = %q", resp, w.chat)
	}
	if len(w.conv.order) != 1 || len(w.restorer.reqs) != 1 {
		t.Fatalf("forks = %v, restores = %+v", w.conv.order, w.restorer.reqs)
	}
}

func TestRestore_TurnFollowedByInteractiveAnswerCutsAtItsTurnEnded(t *testing.T) {
	w := newWorld()
	turn := w.conv.user(t, chatID, me, "choose a color")
	w.conv.assistant(t, chatID, turn.ID, true)
	w.conv.ended(t, chatID, turn.ID, oldSHA) // version ends at 3
	answer, err := conversations.NewPayload(
		conversations.ToolResultView{Preview: "blue", AnsweredBy: me},
		conversations.ToolResultLLM{Output: "blue"},
	)
	if err != nil {
		t.Fatal(err)
	}
	callID, answeredBy := "ask-1", me
	w.conv.put(chatID, conversations.Message{
		Type: conversations.TypeToolResult, AccountID: &answeredBy, TurnID: &turn.ID, ToolCallID: &callID, Payload: answer,
	})
	w.conv.assistant(t, chatID, turn.ID, false)
	w.conv.ended(t, chatID, turn.ID, lastSHA)

	resp, err := w.restore(chatID, turn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ForkedAtPosition != 3 || resp.RestoredSHA != oldSHA {
		t.Fatalf("resp = %+v, want the first turn_ended before the interactive answer", resp)
	}
}

func TestRestore_Errors(t *testing.T) {
	t.Run("unknown turn", func(t *testing.T) {
		w := newWorld()
		if _, err := w.restore(chatID, "missing"); !errors.Is(err, conversations.ErrNotFound) {
			t.Fatalf("err = %v, want not found", err)
		}
	})
	t.Run("turn outside lineage", func(t *testing.T) {
		w := newWorld()
		w.conv.threads["other-thread"] = &fakeThread{}
		foreign := w.conv.turn(t, "other-thread", me, "foreign", oldSHA)
		if _, err := w.restore(chatID, foreign.ID); !errors.Is(err, rewind.ErrTurnNotInLineage) {
			t.Fatalf("err = %v, want turn outside lineage", err)
		}
	})
	t.Run("turn not finished", func(t *testing.T) {
		w := newWorld()
		open := w.conv.user(t, chatID, me, "still running")
		w.conv.assistant(t, chatID, open.ID, false)
		if _, err := w.restore(chatID, open.ID); !errors.Is(err, rewind.ErrTurnNotFinished) {
			t.Fatalf("err = %v, want turn not finished", err)
		}
		if len(w.conv.order) != 0 || len(w.restorer.reqs) != 0 {
			t.Fatalf("forks = %v, restores = %+v", w.conv.order, w.restorer.reqs)
		}
	})
	t.Run("running turn is busy", func(t *testing.T) {
		w := newWorld()
		open := w.conv.user(t, chatID, me, "still running")
		w.busy = true
		if _, err := w.restore(chatID, open.ID); !errors.Is(err, ticket.ErrBusy) {
			t.Fatalf("err = %v, want busy", err)
		}
	})
	t.Run("replaced thread", func(t *testing.T) {
		w := newWorld()
		turn := w.conv.turn(t, chatID, me, "one", oldSHA)
		w.chat = "new-current-thread"
		if _, err := w.restore(chatID, turn.ID); !errors.Is(err, conversations.ErrNotFound) {
			t.Fatalf("err = %v, want not found", err)
		}
	})
}

func TestRestoreMessage(t *testing.T) {
	cases := map[string]string{
		"fix it":                 "Restore to before: «fix it»",
		"  two\n\nlines\t here ": "Restore to before: «two lines here»",
		strings.Repeat("ñ", 70):  "Restore to before: «" + strings.Repeat("ñ", 60) + "»",
		"":                       "Restore to before: «»",
	}
	for in, want := range cases {
		if got := rewind.RestoreMessage(in); got != want {
			t.Errorf("RestoreMessage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = rewind.NewUseCase(nil, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{}, newConv(), nil, rewind.Options{})
}
