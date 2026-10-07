package assistantstatus

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

const (
	me    = "acct-me"
	ana   = "acct-ana"
	orgID = "org-1"
)

var now = time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)

type fakeWork struct {
	items []output.WorkStatusItem
	got   []output.WorkStatusQuery
	err   error
}

// RecentWork applies the query the way the SQL does, over the org's items.
func (f *fakeWork) RecentWork(_ context.Context, q output.WorkStatusQuery) ([]output.WorkStatusItem, error) {
	f.got = append(f.got, q)
	if f.err != nil {
		return nil, f.err
	}
	var out []output.WorkStatusItem
	for _, it := range f.items {
		if it.LastActivityAt.Before(q.Since) {
			continue
		}
		if q.ProjectID != "" && it.ProjectID != q.ProjectID {
			continue
		}
		if q.AccountID != "" && !involves(it, q.AccountID) {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

type fakeStates struct {
	byThread map[string]conversations.StateView
	asked    []conversations.LatestEvents
	err      error
}

func (f *fakeStates) LatestEvents(_ context.Context, q conversations.LatestEvents) (map[string]conversations.Message, error) {
	f.asked = append(f.asked, q)
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]conversations.Message{}
	for _, id := range q.ThreadIDs {
		s, ok := f.byThread[id]
		if !ok {
			continue
		}
		p, _ := conversations.NewPayload(conversations.EventView{Kind: conversations.EventState, State: &s}, nil)
		out[id] = conversations.Message{Type: conversations.TypeEvent, Payload: p}
	}
	return out, nil
}

type fakeAccounts struct{}

func (fakeAccounts) Create(context.Context, auth.Account) error   { return nil }
func (fakeAccounts) Exists(context.Context, string) (bool, error) { return true, nil }
func (fakeAccounts) GetEmailsByAccountIDs(_ context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		switch id {
		case me:
			out[id] = "me@acme.com"
		case ana:
			out[id] = "ana@acme.com"
		}
	}
	return out, nil
}

func fixture() (*fakeWork, *fakeStates) {
	work := &fakeWork{items: []output.WorkStatusItem{
		{TicketID: "t-login", Name: "Fix login redirect", Kind: "INTERACTIVE", Status: "IN_PROGRESS", Substatus: "IN_PROGRESS",
			ProjectID: "p-web", ProjectName: "Web", CreatorAccountID: me, MemberAccountIDs: []string{me},
			ChatThreadID: "chat-login", LastActivityAt: now.Add(-2 * time.Hour), AwaitingUser: true},
		{TicketID: "t-theme", Name: "Dark mode", Kind: "INTERACTIVE", Status: "IN_PROGRESS", Substatus: "IN_PROGRESS",
			ProjectID: "p-web", ProjectName: "Web", CreatorAccountID: ana, MemberAccountIDs: []string{ana, me},
			ChatThreadID: "chat-theme", LastActivityAt: now.Add(-5 * time.Hour)},
		{TicketID: "t-docs", Name: "API docs", Kind: "STANDARD", Status: "IN_REVIEW", Substatus: "IN_REVIEW", Agentic: "APPROVED",
			ProjectID: "p-api", ProjectName: "API", CreatorAccountID: ana, MemberAccountIDs: []string{ana},
			ChatThreadID: "chat-docs", LastActivityAt: now.Add(-20 * time.Hour), AwaitingUser: true},
		{TicketID: "t-orphan", Name: "Cleanup", Kind: "STANDARD", Status: "IN_REVIEW", Substatus: "IN_REVIEW",
			ProjectID: "p-api", ProjectName: "API", LastActivityAt: now.Add(-21 * time.Hour)},
		{TicketID: "t-old", Name: "Old thing", Kind: "STANDARD", Status: "DONE", Substatus: "DONE",
			ProjectID: "p-api", ProjectName: "API", CreatorAccountID: me, LastActivityAt: now.Add(-72 * time.Hour)},
	}}
	states := &fakeStates{byThread: map[string]conversations.StateView{
		"chat-login": {Summary: "The redirect is fixed; deciding about SSO.", Pending: []string{"answer: keep SSO?", "deploy", "tests", "docs"}},
		"chat-theme": {Summary: "Dark mode works on settings."},
	}}
	return work, states
}

func newStatus(work *fakeWork, states *fakeStates) *statusTool {
	svc := NewService(work, states, fakeAccounts{}, nil).(*service)
	svc.now = func() time.Time { return now }
	return svc.Tools(me, orgID)[0].(*statusTool)
}

func run(t *testing.T, tool *statusTool, args string) string {
	t.Helper()
	out, err := tool.Execute(context.Background(), output.LLMToolCall{Name: statusName, Arguments: json.RawMessage(args)})
	if err != nil {
		t.Fatal(err)
	}
	return out.Content
}

func TestStatusMeListsOnlyMyWorkWithStates(t *testing.T) {
	work, states := fixture()
	got := run(t, newStatus(work, states), `{}`)

	if q := work.got[0]; q.AccountID != me || !q.Since.Equal(now.Add(-24*time.Hour)) || q.ProjectID != "" {
		t.Fatalf("query = %+v, want my work of the last 24h", q)
	}
	for _, want := range []string{
		"scope=me", "since 2026-10-06 12:00 UTC (24h ago)", "2 item(s)",
		`"Fix login redirect" — session, IN_PROGRESS, project Web, active 2h ago · WAITING FOR YOUR ANSWER`,
		"Now: The redirect is fixed; deciding about SSO.",
		"Pending: answer: keep SSO?; deploy; tests\n",
		`"Dark mode" — session`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, banned := range []string{"API docs", "Cleanup", "Old thing", "## "} {
		if strings.Contains(got, banned) {
			t.Errorf("scope=me must not show %q:\n%s", banned, got)
		}
	}
}

func TestStatusTeamGroupsByPersonAndFlagsWhoIsAwaited(t *testing.T) {
	work, states := fixture()
	got := run(t, newStatus(work, states), `{"scope":"team"}`)

	if q := work.got[0]; q.AccountID != "" {
		t.Fatalf("team scope filtered by account: %+v", q)
	}
	for _, want := range []string{
		"scope=team", "4 item(s)",
		"## you (me@acme.com) (1)",
		"## ana@acme.com (2)",
		`"Dark mode" — session, IN_PROGRESS, project Web, active 5h ago · with you (me@acme.com)`,
		// Ana's ticket waits on Ana, not on me.
		"approved, ready to publish · waiting for an answer from ana@acme.com",
		"## No one on it (1)",
		`"Cleanup" — ticket, IN_REVIEW, project API, active 21h ago · ready for review`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Index(got, "## No one on it") < strings.Index(got, "## ana@acme.com") {
		t.Error("work with no one on it goes last")
	}
	if strings.Count(got, "WAITING FOR YOUR ANSWER") != 1 {
		t.Errorf("only my own waiting session is flagged as waiting for me:\n%s", got)
	}
}

func TestStatusSince(t *testing.T) {
	work, states := fixture()
	tool := newStatus(work, states)

	got := run(t, tool, `{"since":"2026-10-04"}`)
	if !work.got[0].Since.Equal(time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)) || !strings.Contains(got, "Old thing") {
		t.Fatalf("since a date: query %+v, report:\n%s", work.got[0], got)
	}
	run(t, tool, `{"since":"2026-10-07T09:00:00-03:00"}`)
	if !work.got[1].Since.Equal(time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("since with a zone = %v", work.got[1].Since)
	}
	if got := run(t, tool, `{"since":"2025-01-01"}`); !strings.Contains(got, "clamped to 90 days") || !work.got[2].Since.Equal(now.Add(-maxWindow)) {
		t.Fatalf("an old since is clamped: %v\n%s", work.got[2].Since, got)
	}
	for _, bad := range []string{`{"since":"tomorrow"}`, `{"since":"2026-12-01"}`, `{"scope":"everyone"}`, `{"projectId":"web"}`} {
		if got := run(t, tool, bad); !strings.HasPrefix(got, statusName+": ") {
			t.Errorf("%s: want feedback, got\n%s", bad, got)
		}
	}
	if len(work.got) != 3 {
		t.Fatalf("invalid arguments must not query: %d queries", len(work.got))
	}
	if got := run(t, tool, `{"since":"2026-10-07T11:59:00Z"}`); !strings.Contains(got, "Nothing moved in this period.") {
		t.Fatalf("empty period:\n%s", got)
	}
}

func TestStatusIsBoundToTheOrganizationAndPerson(t *testing.T) {
	work, states := fixture()
	tool := newStatus(work, states)
	// The schema closes the arguments: no organization or account to pass.
	var schema struct {
		Properties           map[string]any `json:"properties"`
		AdditionalProperties bool           `json:"additionalProperties"`
	}
	if err := json.Unmarshal(tool.Schema().Schema, &schema); err != nil {
		t.Fatal(err)
	}
	if schema.AdditionalProperties || len(schema.Properties) != 3 {
		t.Fatalf("schema = %+v", schema)
	}
	run(t, tool, `{"scope":"team"}`)
	if len(states.asked) != 1 || states.asked[0].OrganizationID != orgID || states.asked[0].Kind != conversations.EventState {
		t.Fatalf("state reads = %+v, want the bound organization", states.asked)
	}
	if got := strings.Join(states.asked[0].ThreadIDs, ","); got != "chat-login,chat-theme,chat-docs" {
		t.Fatalf("threads = %s, want only the listed sessions' threads", got)
	}
	run(t, tool, `{"scope":"team","projectId":"0193a5b0-0000-7000-8000-000000000001"}`)
	if work.got[1].ProjectID != "0193a5b0-0000-7000-8000-000000000001" {
		t.Fatalf("project filter = %q", work.got[1].ProjectID)
	}
	svc := NewService(work, states, nil, nil)
	if len(svc.Tools(me, "")) != 0 || len(svc.Tools("", orgID)) != 0 {
		t.Fatal("no tool without both the person and the organization")
	}
}

func TestStatusSurvivesMissingStatesAndNames(t *testing.T) {
	work, states := fixture()
	states.err = errors.New("down")
	svc := NewService(work, states, nil, nil).(*service)
	svc.now = func() time.Time { return now }
	got := run(t, svc.Tools(me, orgID)[0].(*statusTool), `{"scope":"team"}`)
	if !strings.Contains(got, `"Fix login redirect"`) || strings.Contains(got, "Now:") || !strings.Contains(got, "## account acct-ana") {
		t.Fatalf("report without states or e-mails:\n%s", got)
	}

	work.err = errors.New("db down")
	if _, err := svc.Tools(me, orgID)[0].Execute(context.Background(), output.LLMToolCall{Arguments: json.RawMessage(`{}`)}); err == nil {
		t.Fatal("a failed read of the work is an error")
	}
}
