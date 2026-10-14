package threadsv2

import (
	"context"
	"encoding/json"
	"naokiagents/service/core/application/interfaces"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	getconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/get"
	forksession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/fork"
	rewindsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	versionmarks "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/versionmarks"
	"naokiagents/service/core/domain/auth"
	domchat "naokiagents/service/core/domain/chat"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/conversations"
)

const (
	orgID     = "o-1"
	accountID = "a-1"
	projectID = "prj-1"
	ticketID  = "t-1"
	threadID  = "0190a000-0000-7000-8000-000000000001"
)

// fakeConversations is an in-memory history: one thread, rows in position
// order, Tail and List with the service's contract (oldest first; Tail is the
// newest rows strictly before BeforePosition; List.Next set only when more).
type fakeConversations struct {
	thread   conversations.Thread
	state    conversations.ThreadState
	rows     []conversations.Message
	lastTail conversations.Tail
	lastList conversations.List
	marks    map[string]conversations.VersionMark
}

func (f *fakeConversations) GetThread(_ context.Context, q conversations.GetThread) (conversations.Thread, error) {
	if q.OrganizationID != f.thread.OrganizationID || q.ThreadID != f.thread.ID {
		return conversations.Thread{}, conversations.ErrNotFound
	}
	return f.thread, nil
}

func (f *fakeConversations) LatestEvents(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error) {
	return nil, nil
}

func (f *fakeConversations) ThreadState(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
	return f.state, nil
}

func (f *fakeConversations) Tail(_ context.Context, q conversations.Tail) ([]conversations.Message, error) {
	f.lastTail = q
	var out []conversations.Message
	for i := len(f.rows) - 1; i >= 0 && len(out) < q.MaxRows; i-- {
		if q.BeforePosition > 0 && *f.rows[i].Position >= q.BeforePosition {
			continue
		}
		out = append(out, f.rows[i])
	}
	sort.Slice(out, func(a, b int) bool { return *out[a].Position < *out[b].Position })
	return out, nil
}

func (f *fakeConversations) List(_ context.Context, q conversations.List) (conversations.Page, error) {
	f.lastList = q
	var all []conversations.Message
	for _, m := range f.rows {
		if *m.Position > q.AfterPosition {
			all = append(all, m)
		}
	}
	p := conversations.Page{Messages: all}
	if len(all) > q.Limit {
		p.Messages = all[:q.Limit]
		p.Next = *p.Messages[q.Limit-1].Position
	}
	return p, nil
}

func (f *fakeConversations) GetMessage(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
	for _, row := range f.rows {
		if row.ID == q.MessageID {
			return row, nil
		}
	}
	return conversations.Message{}, conversations.ErrNotFound
}

func (f *fakeConversations) Append(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
	rows := make([]conversations.Message, 0, len(cmd.Messages))
	for _, row := range cmd.Messages {
		rows = append(rows, f.add(conversations.Message{
			ID: row.ID, Type: row.Type, AccountID: row.AccountID, AgentID: row.AgentID,
			TurnID: row.TurnID, ParentMessageID: row.ParentMessageID, ToolCallID: row.ToolCallID, Payload: row.Payload,
		}))
	}
	return rows, nil
}

func (f *fakeConversations) ListVersionMarks(_ context.Context, _ conversations.ListVersionMarks) ([]conversations.VersionMark, error) {
	var out []conversations.VersionMark
	for _, mark := range f.marks {
		out = append(out, mark)
	}
	return out, nil
}

func (f *fakeConversations) SetVersionMark(_ context.Context, cmd conversations.SetVersionMark) (*conversations.VersionMark, error) {
	if f.marks == nil {
		f.marks = map[string]conversations.VersionMark{}
	}
	if cmd.Name == nil && !cmd.Favorite {
		delete(f.marks, cmd.TurnID)
		return nil, nil
	}
	mark := conversations.VersionMark{TurnID: cmd.TurnID, Name: cmd.Name, Favorite: cmd.Favorite, UpdatedAt: time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)}
	f.marks[cmd.TurnID] = mark
	return &mark, nil
}

// add appends a published row at the next position.
func (f *fakeConversations) add(m conversations.Message) conversations.Message {
	pos := int64(len(f.rows) + 1)
	at := time.Date(2026, 10, 3, 0, 0, int(pos), 0, time.UTC)
	m.OrganizationID, m.ThreadID, m.Position, m.PublishedAt, m.CreatedAt = orgID, threadID, &pos, &at, at
	if m.ID == "" {
		m.ID = "m-" + strconv.FormatInt(pos, 10)
	}
	f.rows = append(f.rows, m)
	return m
}

func payload(t *testing.T, view, llm any) conversations.Payload {
	t.Helper()
	p, err := conversations.NewPayload(view, llm)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func strp(s string) *string { return &s }

// fakeEnforcer grants exactly the "scope:resource:action" keys in allow and
// records every check, so a test can pin which permission a type asks for.
type fakeEnforcer struct {
	allow  map[string]bool
	checks []string
}

func (f *fakeEnforcer) check(scope, resource, action string) error {
	key := scope + ":" + resource + ":" + action
	f.checks = append(f.checks, key)
	if f.allow[key] {
		return nil
	}
	return output.ErrForbidden
}

func (f *fakeEnforcer) Can(_ context.Context, _, org, resource, action string) error {
	return f.check(org, resource, action)
}

func (f *fakeEnforcer) CanInProject(_ context.Context, _, project, resource, action string) error {
	return f.check(project, resource, action)
}

func (f *fakeEnforcer) IsOwner(context.Context, string, string) (bool, error) { return false, nil }

type fakeTickets struct {
	output.TicketRepository
	tickets map[string]*ticket.Ticket
}

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	return f.tickets[id], nil
}

type fakeTrackers struct {
	output.TicketTrackerRepository
}

func (fakeTrackers) GetByID(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
	if id != "tr-1" {
		return nil, nil
	}
	return &tickettracker.TicketTracker{ID: "tr-1", ProjectID: projectID}, nil
}

// fakeChats backs the real getconversation use case the way the chat bridge
// does: only ASSISTANT threads are conversations.
type fakeChats struct {
	output.ChatRepository
	conv *fakeConversations
}

func (f fakeChats) GetConversation(ctx context.Context, id string) (domchat.Conversation, error) {
	th, err := f.conv.GetThread(ctx, conversations.GetThread{OrganizationID: orgID, ThreadID: id})
	if err != nil || th.Type != conversations.ThreadAssistant {
		return domchat.Conversation{}, domchat.ErrNotFound
	}
	createdBy := ""
	if th.CreatedBy != nil {
		createdBy = *th.CreatedBy
	}
	return domchat.Conversation{ID: th.ID, OrganizationID: th.OrganizationID, CreatedBy: createdBy}, nil
}

type fakeLogger struct{ entries []domainlog.Entry }

func (f *fakeLogger) With(func(domainlog.Unknown) domainlog.Unknown) output.Logger { return f }
func (f *fakeLogger) Log(l domainlog.Writable)                                     { f.entries = append(f.entries, domainlog.Snapshot(l)) }

// env is one test's world: a thread of the given type, its history, and the
// org-scoped dependencies the handlers resolve from the request scope.
type fakeAccounts struct {
	emails map[string]string
	asked  []string
	err    error
}

func (f *fakeAccounts) GetEmailsByAccountIDs(_ context.Context, ids []string) (map[string]string, error) {
	f.asked = ids
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]string{}
	for _, id := range ids {
		if e, ok := f.emails[id]; ok {
			out[id] = e
		}
	}
	return out, nil
}

type env struct {
	// rewind, when set, is the session rewind use case the scope serves.
	rewind       *rewindsession.UseCase
	forkSession  *forksession.UseCase
	versionMarks *versionmarks.UseCase
	accounts     *fakeAccounts
	attachments  interfaces.MessageAttachmentsService
	conv         *fakeConversations
	enforcer     *fakeEnforcer
	tickets      *fakeTickets
	logger       *fakeLogger
	handler      *Handler
}

func newEnv(typ conversations.ThreadType) *env {
	th := conversations.Thread{OrganizationID: orgID, ID: threadID, Type: typ, CreatedBy: strp(accountID)}
	if typ != conversations.ThreadAssistant {
		th.TicketID = strp(ticketID)
	}
	e := &env{
		conv:     &fakeConversations{thread: th},
		enforcer: &fakeEnforcer{allow: map[string]bool{}},
		tickets:  &fakeTickets{tickets: map[string]*ticket.Ticket{ticketID: {ID: ticketID, TicketTrackerID: "tr-1"}}},
		logger:   &fakeLogger{},
	}
	e.accounts = &fakeAccounts{emails: map[string]string{}}
	e.handler = NewHandler(e.conv, e.accounts, e.logger)
	return e
}

// allowAll grants the permission each type's old route needs.
func (e *env) allowAll() *env {
	for _, k := range []string{orgID + ":chat:use", orgID + ":session:use", projectID + ":tickets:read"} {
		e.enforcer.allow[k] = true
	}
	return e
}

func (e *env) request(target string) *http.Request {
	return e.requestWith(http.MethodGet, target, "")
}

func (e *env) requestWith(method, target, body string) *http.Request {
	f := testorgscope.New()
	b := f.Builder()
	_ = di.AddScoped(b, func(di.Resolver) (output.PermissionEnforcer, error) { return e.enforcer, nil })
	_ = di.AddScoped(b, func(di.Resolver) (output.TicketRepository, error) { return e.tickets, nil })
	_ = di.AddScoped(b, func(di.Resolver) (output.TicketTrackerRepository, error) { return fakeTrackers{}, nil })
	_ = di.AddScoped(b, func(di.Resolver) (*getconversation.UseCase, error) {
		return getconversation.NewUseCase(fakeChats{conv: e.conv}), nil
	})
	if e.rewind != nil {
		_ = di.AddScoped(b, func(di.Resolver) (*rewindsession.UseCase, error) { return e.rewind, nil })
	}
	if e.forkSession != nil {
		_ = di.AddScoped(b, func(di.Resolver) (*forksession.UseCase, error) { return e.forkSession, nil })
	}
	if e.versionMarks != nil {
		_ = di.AddScoped(b, func(di.Resolver) (*versionmarks.UseCase, error) { return e.versionMarks, nil })
	}
	if e.attachments != nil {
		_ = di.AddScoped(b, func(di.Resolver) (interfaces.MessageAttachmentsService, error) { return e.attachments, nil })
	}
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.SetPathValue("threadId", threadID)
	ctx := authctx.WithAccount(req.Context(), &auth.Account{ID: accountID})
	return req.WithContext(f.BindOrg(ctx, orgID))
}

func (e *env) messages(t *testing.T, query string) (*httptest.ResponseRecorder, MessagesResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	e.handler.ListMessages(rec, e.request("/v2/threads/"+threadID+"/messages"+query))
	var out MessagesResponse
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return rec, out
}

func (e *env) thread(t *testing.T) (*httptest.ResponseRecorder, ThreadResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	e.handler.GetThread(rec, e.request("/v2/threads/"+threadID))
	var out ThreadResponse
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return rec, out
}

func newRecorder() *httptest.ResponseRecorder { return httptest.NewRecorder() }
