package assistantplan_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/chat/assistantplan"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	"naokiagents/service/core/domain/backlog"
	"naokiagents/service/core/ports/output"
)

type fakeGenerate struct{ last generatebacklog.Command }

func (f *fakeGenerate) Execute(_ context.Context, c generatebacklog.Command) (generatebacklog.Response, error) {
	f.last = c
	return generatebacklog.Response{Backlog: backlog.Backlog{
		ProductType: c.ProductType,
		Sections: []backlog.BacklogSection{{
			Title:    "Auth",
			Children: []backlog.BacklogTask{{Title: "Login screen", Priority: backlog.PriorityHigh}},
		}},
		Stories: []backlog.StorySection{{
			Title:    "Onboarding",
			Children: []backlog.StoryItem{{Title: "Sign up", Description: "As a user, I want to sign up."}},
		}},
		Routes: []backlog.RouteSection{{
			Title:    "Auth",
			Children: []backlog.RouteItem{{Title: "/login"}},
		}},
	}}, nil
}

type fakeCreate struct {
	called             bool
	lastClarifications []createbacklog.Clarification
}

func (f *fakeCreate) Execute(_ context.Context, c createbacklog.Command) (createbacklog.Response, error) {
	f.called = true
	f.lastClarifications = c.Clarifications
	return createbacklog.Response{
		ProjectID:      "pj-1",
		ProjectName:    "Demo",
		TrackerID:      "tr-1",
		TicketsCreated: 1,
		AgentID:        "ag-1",
		AgentName:      "Demo — Lead Engineer",
		SkillID:        "sk-1",
		SkillName:      "Demo — Build Playbook",
	}, nil
}

func call(args map[string]any) output.LLMToolCall {
	raw, _ := json.Marshal(args)
	return output.LLMToolCall{Arguments: raw}
}

func newSvc() (interface {
	Tools(string) []agentloopsvc.Tool
}, *fakeGenerate, *fakeCreate) {
	g := &fakeGenerate{}
	c := &fakeCreate{}
	return assistantplan.NewService(g, c, output.Discard), g, c
}

func find(t *testing.T, tools []agentloopsvc.Tool, name string) agentloopsvc.Tool {
	t.Helper()
	for _, tl := range tools {
		if tl.Schema().Name == name {
			return tl
		}
	}
	t.Fatalf("tool %q not found", name)
	return nil
}

func TestTools_PlanSet(t *testing.T) {
	svc, _, _ := newSvc()
	tools := svc.Tools("acc-1")
	if len(tools) != 3 {
		t.Fatalf("tools = %d, want 3", len(tools))
	}
	find(t, tools, "naoki_choose_design_style")
	find(t, tools, "naoki_plan_backlog")
	find(t, tools, "naoki_create_project_from_plan")
}

func TestChooseDesignStyle_ReturnsPickerCanvasCard(t *testing.T) {
	svc, _, _ := newSvc()
	tool := find(t, svc.Tools("acc-1"), "naoki_choose_design_style")
	out, err := tool.Execute(context.Background(), call(map[string]any{}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !out.Abort || out.StopReason != agentloopsvc.StopDone {
		t.Errorf("choose_design_style must end the turn for the canvas: abort=%v reason=%q", out.Abort, out.StopReason)
	}
	for _, want := range []string{`"card":"design_style"`, `"key":"minimal"`, `"key":"neobrutalism"`, `"default":true`} {
		if !strings.Contains(out.Content, want) {
			t.Errorf("style card missing %q\n--- got ---\n%s", want, out.Content)
		}
	}
}

func TestPlanBacklog_ReturnsEditableCanvasCard(t *testing.T) {
	svc, _, c := newSvc()
	tool := find(t, svc.Tools("acc-1"), "naoki_plan_backlog")
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":         "App",
		"description":  "An app",
		"product_type": "mobile",
		"clarifications": []map[string]any{
			{"question": "Who is the primary user?", "answer": "Small business owners."},
			{"question": "Which platforms?", "answer": "Mobile first."},
			{"question": "Must-have for v1?", "answer": "Login."},
		},
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !out.Abort || out.StopReason != agentloopsvc.StopDone {
		t.Errorf("plan_backlog must end the turn for canvas editing: abort=%v reason=%q", out.Abort, out.StopReason)
	}

	var card struct {
		Card        string `json:"card"`
		Name        string `json:"name"`
		ProductType string `json:"product_type"`
		Sections    []struct {
			Title    string `json:"title"`
			Children []struct {
				Title    string `json:"title"`
				Priority string `json:"priority"`
			} `json:"children"`
		} `json:"sections"`
		Stories []struct {
			Children []struct {
				Title string `json:"title"`
			} `json:"children"`
		} `json:"stories"`
		Routes []struct {
			Children []struct {
				Title string `json:"title"`
			} `json:"children"`
		} `json:"routes"`
	}
	if err := json.Unmarshal([]byte(out.Content), &card); err != nil {
		t.Fatalf("plan output is not a JSON card: %v\n%s", err, out.Content)
	}
	if card.Card != "plan_backlog" {
		t.Errorf("card discriminator = %q, want plan_backlog", card.Card)
	}
	if card.Name != "App" || card.ProductType != "mobile" {
		t.Errorf("card name/product_type = %q/%q", card.Name, card.ProductType)
	}
	if len(card.Sections) != 1 || len(card.Sections[0].Children) != 1 ||
		card.Sections[0].Children[0].Title != "Login screen" {
		t.Errorf("sections not carried into card: %+v", card.Sections)
	}
	if len(card.Stories) != 1 || len(card.Stories[0].Children) != 1 ||
		card.Stories[0].Children[0].Title != "Sign up" {
		t.Errorf("stories not carried into card: %+v", card.Stories)
	}
	if len(card.Routes) != 1 || len(card.Routes[0].Children) != 1 ||
		card.Routes[0].Children[0].Title != "/login" {
		t.Errorf("routes not carried into card: %+v", card.Routes)
	}
	if c.called {
		t.Error("plan_backlog must not create a project")
	}
}

func TestPlanBacklog_RequiresClarifications(t *testing.T) {
	svc, g, _ := newSvc()
	tool := find(t, svc.Tools("acc-1"), "naoki_plan_backlog")

	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":        "App",
		"description": "An app",
		"clarifications": []map[string]any{
			{"question": "Who is the primary user?", "answer": "Small business owners."},
		},
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if out.Abort {
		t.Error("plan_backlog must keep the turn going to gather more clarifications")
	}
	if g.last.Name != "" {
		t.Error("plan_backlog must not generate a plan before clarifications are gathered")
	}
	if !strings.Contains(out.Content, "clarifying questions") {
		t.Errorf("expected guidance to gather clarifications, got %q", out.Content)
	}
}

func TestPlanBacklog_ClarificationsFeedGeneration(t *testing.T) {
	svc, g, _ := newSvc()
	tool := find(t, svc.Tools("acc-1"), "naoki_plan_backlog")
	_, err := tool.Execute(context.Background(), call(map[string]any{
		"name":        "App",
		"description": "An app",
		"clarifications": []map[string]any{
			{"question": "Who is the primary user?", "answer": "Small business owners."},
			{"question": "Which platforms?", "answer": "Mobile first."},
			{"question": "Must-have for v1?", "answer": "Login."},
		},
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(g.last.Description, "Small business owners.") {
		t.Errorf("clarifications not fed into generation: %q", g.last.Description)
	}
}

func TestCreateProjectFromPlan_Persists(t *testing.T) {
	svc, _, c := newSvc()
	tool := find(t, svc.Tools("acc-1"), "naoki_create_project_from_plan")
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":        "App",
		"description": "An app",
		"clarifications": []map[string]any{
			{"question": "Who is the primary user?", "answer": "Small business owners."},
			{"question": "Which platforms?", "answer": "Web first."},
			{"question": "Must-have for v1?", "answer": "Invoicing."},
		},
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !c.called {
		t.Fatal("expected project creation")
	}
	if !strings.Contains(out.Content, "pj-1") || !strings.Contains(out.Content, "ag-1") || !strings.Contains(out.Content, "sk-1") {
		t.Errorf("output = %q", out.Content)
	}
}

func TestCreateProjectFromPlan_RequiresClarifications(t *testing.T) {
	svc, _, c := newSvc()
	tool := find(t, svc.Tools("acc-1"), "naoki_create_project_from_plan")

	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":        "App",
		"description": "An app",
		"clarifications": []map[string]any{
			{"question": "Who is the primary user?", "answer": "Small business owners."},
		},
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if c.called {
		t.Error("must not create a project without enough clarifications")
	}
	if !strings.Contains(out.Content, "clarifying questions") {
		t.Errorf("expected guidance to gather clarifications, got %q", out.Content)
	}
}

func TestCreateProjectFromPlan_ClarificationsReachCreate(t *testing.T) {
	svc, _, c := newSvc()
	tool := find(t, svc.Tools("acc-1"), "naoki_create_project_from_plan")
	_, err := tool.Execute(context.Background(), call(map[string]any{
		"name":        "App",
		"description": "An app",
		"clarifications": []map[string]any{
			{"question": "Who is the primary user?", "answer": "Small business owners."},
			{"question": "Which platforms?", "answer": "Web first."},
			{"question": "Must-have for v1?", "answer": "Invoicing."},
		},
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(c.lastClarifications) != 3 {
		t.Fatalf("clarifications = %d, want 3", len(c.lastClarifications))
	}
	if c.lastClarifications[0].Answer != "Small business owners." {
		t.Errorf("clarification answer not threaded into create: %+v", c.lastClarifications[0])
	}
}
