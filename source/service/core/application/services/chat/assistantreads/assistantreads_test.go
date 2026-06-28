package assistantreads_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/services/chat/assistantreads"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/ports/output"
)

type stubEvents struct {
	testutil.TicketEventGetByIDNoop
}

func (stubEvents) Append(context.Context, ticketevent.Event) (string, error) { return "evt-1", nil }
func (stubEvents) LastByKind(context.Context, string, ticketevent.Kind) (*ticketevent.Event, error) {
	return nil, nil
}
func (stubEvents) CountByKindSince(context.Context, string, ticketevent.Kind, time.Time) (int, error) {
	return 0, nil
}

func testEvents() output.TicketEventRepository { return stubEvents{} }

func TestTools_ReturnsSixReadTools(t *testing.T) {
	svc := assistantreads.NewService(
		&testutil.MockTicketRepository{},
		&testutil.MockTicketTrackerRepository{},
		&testutil.MockProjectRepository{},
		testEvents(),
		output.Discard,
	)
	tools := svc.Tools("org-1")
	if len(tools) != 6 {
		t.Fatalf("tools = %d, want 6", len(tools))
	}
	names := map[string]bool{}
	for _, tool := range tools {
		names[tool.Schema().Name] = true
	}
	for _, want := range []string{
		"naoki_get_ticket",
		"naoki_list_tickets",
		"naoki_list_threads",
		"naoki_get_thread",
		"naoki_list_relations",
		"naoki_list_activity",
	} {
		if !names[want] {
			t.Fatalf("missing tool %q; got %v", want, names)
		}
	}
}

func TestListTicketsTool_OrgWideBeyondTenProjects(t *testing.T) {
	projects := make([]project.Summary, 0, 55)
	for i := 1; i <= 55; i++ {
		projects = append(projects, project.Summary{ID: fmt.Sprintf("proj-%d", i)})
	}
	projectsRepo := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, organizationID string, offset, limit int) ([]project.Summary, int, error) {
			if organizationID != "org-1" {
				t.Fatalf("org = %q", organizationID)
			}
			if offset >= len(projects) {
				return nil, len(projects), nil
			}
			end := offset + limit
			if end > len(projects) {
				end = len(projects)
			}
			return projects[offset:end], len(projects), nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		ListByProjectAndStatusesFn: func(_ context.Context, projectID string, _ []ticket.Status) ([]ticket.Ticket, error) {
			if projectID == "proj-55" {
				return []ticket.Ticket{{ID: "t-55", Name: "found"}}, nil
			}
			return nil, nil
		},
	}
	svc := assistantreads.NewService(
		tickets,
		&testutil.MockTicketTrackerRepository{},
		projectsRepo,
		testEvents(),
		output.Discard,
	)
	args, _ := json.Marshal(map[string]any{"limit": 50})
	for _, tool := range svc.Tools("org-1") {
		if tool.Schema().Name != "naoki_list_tickets" {
			continue
		}
		out, err := tool.Execute(context.Background(), output.LLMToolCall{
			ID: "c1", Name: "naoki_list_tickets", Arguments: args,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Content, "t-55") {
			t.Fatalf("content = %q", out.Content)
		}
		return
	}
	t.Fatal("naoki_list_tickets tool not found")
}
