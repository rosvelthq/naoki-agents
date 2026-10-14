package assistantwrites_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/services/chat/assistantwrites"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

// Ids in the caller's organization. The repositories are organization-scoped,
// so anything else (foreignID) reads as missing, exactly like production.
const (
	ownProjectID = "11111111-1111-4111-8111-111111111111"
	ownTicketID  = "22222222-2222-4222-8222-222222222222"
	ownTrackerID = "33333333-3333-4333-8333-333333333333"
	foreignID    = "99999999-9999-4999-8999-999999999999"
)

func suggestActionsSvc() assistantwrites.Deps {
	deps, _, _ := newDeps()
	deps.Projects = &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, id string) (*project.Project, error) {
			if id == ownProjectID {
				return &project.Project{ID: id, Name: "Shop"}, nil
			}
			return nil, nil
		},
	}
	deps.Tickets = &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == ownTicketID {
				return &ticket.Ticket{ID: id, Name: "Fix checkout", TicketTrackerID: ownTrackerID}, nil
			}
			return nil, nil
		},
	}
	deps.Trackers = &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			if id == ownTrackerID {
				return &tickettracker.TicketTracker{ID: id, ProjectID: ownProjectID}, nil
			}
			return nil, nil
		},
	}
	return deps
}

func runSuggest(t *testing.T, args map[string]any) string {
	t.Helper()
	svc := assistantwrites.NewService(suggestActionsSvc())
	out, err := find(t, svc, "naoki_suggest_actions").Execute(context.Background(), call(args))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	return out.Content
}

func act(label, kind string, extra map[string]any) map[string]any {
	a := map[string]any{"label": label, "kind": kind}
	for k, v := range extra {
		a[k] = v
	}
	return a
}

type card struct {
	Card    string `json:"card"`
	Actions []struct {
		Label  string            `json:"label"`
		Kind   string            `json:"kind"`
		Target map[string]string `json:"target"`
		Text   string            `json:"text"`
		Draft  string            `json:"draft"`
	} `json:"actions"`
}

func decodeCard(t *testing.T, content string) card {
	t.Helper()
	var c card
	if err := json.Unmarshal([]byte(content), &c); err != nil {
		t.Fatalf("expected a card, got %q (%v)", content, err)
	}
	if c.Card != "action_buttons" {
		t.Fatalf("card = %q", c.Card)
	}
	return c
}

func TestSuggestActions_EmitsValidatedCard(t *testing.T) {
	content := runSuggest(t, map[string]any{"actions": []any{
		act("Open project", "navigate", map[string]any{"target": map[string]any{"kind": "project", "project_id": ownProjectID}}),
		act("Environment", "navigate", map[string]any{"target": map[string]any{"kind": "project_settings", "project_id": ownProjectID, "tab": "environment"}}),
		act("Open preview", "navigate", map[string]any{"target": map[string]any{"kind": "ticket", "ticket_id": ownTicketID, "view": "preview"}}),
		act("Ask for a test", "draft_message", map[string]any{"text": "  Add a test for the checkout  "}),
	}})
	c := decodeCard(t, content)
	if len(c.Actions) != 4 {
		t.Fatalf("actions = %d: %s", len(c.Actions), content)
	}
	if got := c.Actions[0].Target; got["kind"] != "project" || got["projectId"] != ownProjectID || got["projectName"] != "Shop" {
		t.Errorf("project target = %v", got)
	}
	if got := c.Actions[1].Target; got["tab"] != "environment" || got["projectName"] != "Shop" {
		t.Errorf("project_settings target = %v", got)
	}
	got := c.Actions[2].Target
	if got["kind"] != "ticket" || got["ticketId"] != ownTicketID || got["ticketTitle"] != "Fix checkout" ||
		got["view"] != "preview" || got["projectId"] != ownProjectID || got["projectName"] != "Shop" {
		t.Errorf("ticket target = %v", got)
	}
	if c.Actions[3].Kind != "draft_message" || c.Actions[3].Text != "Add a test for the checkout" || c.Actions[3].Target != nil {
		t.Errorf("draft action = %+v", c.Actions[3])
	}
	for _, forbidden := range []string{"url", "http", "message", "send"} {
		if strings.Contains(strings.ToLower(content), `"`+forbidden) {
			t.Errorf("card leaks %q: %s", forbidden, content)
		}
	}
}

func TestSuggestActions_TargetsWithoutIds(t *testing.T) {
	c := decodeCard(t, runSuggest(t, map[string]any{"actions": []any{
		act("MCP", "navigate", map[string]any{"target": map[string]any{"kind": "mcp_servers"}}),
		act("GitHub", "navigate", map[string]any{"target": map[string]any{"kind": "github_settings"}}),
		act("Billing", "navigate", map[string]any{"target": map[string]any{"kind": "settings", "tab": "billing"}}),
		act("Session", "navigate", map[string]any{"target": map[string]any{"kind": "session", "ticket_id": ownTicketID}}),
	}}))
	kinds := []string{}
	for _, a := range c.Actions {
		kinds = append(kinds, a.Target["kind"])
	}
	if strings.Join(kinds, ",") != "mcp_servers,github_settings,settings,session" {
		t.Errorf("kinds = %v", kinds)
	}
	if c.Actions[2].Target["tab"] != "billing" {
		t.Errorf("settings tab = %v", c.Actions[2].Target)
	}
}

func TestSuggestActions_SessionNavigateAcceptsDraft(t *testing.T) {
	c := decodeCard(t, runSuggest(t, map[string]any{"actions": []any{
		act("Open session", "navigate", map[string]any{
			"target": map[string]any{"kind": "session", "ticket_id": ownTicketID},
			"draft":  strings.Repeat("ñ", 4000),
		}),
	}}))
	if len(c.Actions) != 1 || c.Actions[0].Draft != strings.Repeat("ñ", 4000) {
		t.Fatalf("action = %+v", c.Actions)
	}
}

// Every rejection returns a correctable message (not a card, not a run error).
func TestSuggestActions_Rejects(t *testing.T) {
	nav := func(target map[string]any) []any {
		return []any{act("Go", "navigate", map[string]any{"target": target})}
	}
	cases := []struct {
		name    string
		actions any
		want    string
	}{
		{"no actions", []any{}, "at least one action"},
		{"too many", []any{
			act("a", "draft_message", map[string]any{"text": "a"}), act("b", "draft_message", map[string]any{"text": "b"}),
			act("c", "draft_message", map[string]any{"text": "c"}), act("d", "draft_message", map[string]any{"text": "d"}),
			act("e", "draft_message", map[string]any{"text": "e"}),
		}, "at most 4"},
		{"open_url kind", []any{act("Docs", "open_url", nil)}, `invalid kind "open_url"`},
		{"send_message kind", []any{act("Say yes", "send_message", nil)}, `invalid kind "send_message"`},
		{"raw url field", []any{act("Docs", "navigate", map[string]any{"url": "https://evil.example"})}, "no url field"},
		{"url as project id", nav(map[string]any{"kind": "project", "project_id": "https://evil.example/p"}), "is not a project id"},
		{"url as target kind", nav(map[string]any{"kind": "https://evil.example"}), "invalid target.kind"},
		{"foreign project", nav(map[string]any{"kind": "project", "project_id": foreignID}), "not found in this organization"},
		{"foreign project settings", nav(map[string]any{"kind": "project_settings", "project_id": foreignID}), "not found in this organization"},
		{"foreign ticket", nav(map[string]any{"kind": "ticket", "ticket_id": foreignID}), "not found in this organization"},
		{"foreign session", nav(map[string]any{"kind": "session", "ticket_id": foreignID}), "not found in this organization"},
		{"missing project id", nav(map[string]any{"kind": "project"}), "requires project_id"},
		{"missing target", []any{act("Go", "navigate", nil)}, "requires a target"},
		{"bad project tab", nav(map[string]any{"kind": "project_settings", "project_id": ownProjectID, "tab": "danger"}), "invalid project_settings tab"},
		{"bad settings tab", nav(map[string]any{"kind": "settings", "tab": "members-invite"}), "invalid settings tab"},
		{"bad view", nav(map[string]any{"kind": "ticket", "ticket_id": ownTicketID, "view": "logs"}), "invalid ticket view"},
		{"stray id", nav(map[string]any{"kind": "mcp_servers", "project_id": ownProjectID}), "does not take project_id"},
		{"empty label", []any{act(" ", "draft_message", map[string]any{"text": "hi"})}, "label is required"},
		{"long label", []any{act(strings.Repeat("x", 41), "draft_message", map[string]any{"text": "hi"})}, "longer than 40"},
		{"multiline label", []any{act("a\nb", "draft_message", map[string]any{"text": "hi"})}, "single line"},
		{"empty draft", []any{act("Ask", "draft_message", nil)}, "requires text"},
		{"long draft", []any{act("Ask", "draft_message", map[string]any{"text": strings.Repeat("y", 501)})}, "longer than 500"},
		{"draft with target", []any{act("Ask", "draft_message", map[string]any{"text": "hi", "target": map[string]any{"kind": "mcp_servers"}})}, "not a target"},
		{"draft on project", []any{act("Go", "navigate", map[string]any{"target": map[string]any{"kind": "project", "project_id": ownProjectID}, "draft": "hello"})}, "only valid when navigating to a session"},
		{"long session draft", []any{act("Go", "navigate", map[string]any{"target": map[string]any{"kind": "session", "ticket_id": ownTicketID}, "draft": strings.Repeat("y", 4001)})}, "longer than 4000"},
		{"draft_message with draft", []any{act("Ask", "draft_message", map[string]any{"text": "hi", "draft": "hello"})}, "not a session draft"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			content := runSuggest(t, map[string]any{"actions": tc.actions})
			if strings.Contains(content, `"card"`) {
				t.Fatalf("emitted a card: %s", content)
			}
			if !strings.Contains(content, tc.want) {
				t.Errorf("content = %q, want it to contain %q", content, tc.want)
			}
		})
	}
}

func TestSuggestActions_LimitsAreInclusive(t *testing.T) {
	c := decodeCard(t, runSuggest(t, map[string]any{"actions": []any{
		act(strings.Repeat("é", 40), "draft_message", map[string]any{"text": strings.Repeat("ñ", 500)}),
	}}))
	if len(c.Actions) != 1 {
		t.Fatalf("actions = %d", len(c.Actions))
	}
}

func TestSuggestActions_ProjectTargetsNeedTheRepository(t *testing.T) {
	deps := suggestActionsSvc()
	deps.Projects = nil
	svc := assistantwrites.NewService(deps)
	out, err := find(t, svc, "naoki_suggest_actions").Execute(context.Background(), call(map[string]any{"actions": []any{
		act("Open", "navigate", map[string]any{"target": map[string]any{"kind": "project", "project_id": ownProjectID}}),
	}}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Content, `"card"`) || !strings.Contains(out.Content, "not available") {
		t.Errorf("content = %q", out.Content)
	}
}
