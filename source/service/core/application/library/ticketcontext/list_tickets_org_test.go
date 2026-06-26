package ticketcontext_test

import (
	"context"
	"fmt"
	"testing"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func TestListTicketsInOrg_PaginatesBeyondTenProjects(t *testing.T) {
	projects := make([]project.Summary, 0, 55)
	for i := 1; i <= 55; i++ {
		projects = append(projects, project.Summary{ID: fmt.Sprintf("proj-%d", i), Name: fmt.Sprintf("p%d", i)})
	}
	listCalls := 0
	projectsRepo := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, organizationID string, offset, limit int) ([]project.Summary, int, error) {
			if organizationID != "org-1" {
				t.Fatalf("org = %q", organizationID)
			}
			listCalls++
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
			if projectID != "proj-55" {
				return nil, nil
			}
			return []ticket.Ticket{{ID: "t-55", Name: "fifty-fifth project ticket"}}, nil
		},
	}
	rows, err := ticketcontext.ListTicketsInOrg(context.Background(), ticketcontext.Repos{
		Tickets:  tickets,
		Projects: projectsRepo,
		Log:      output.Discard,
	}, "org-1", ticketcontext.ListTicketsInOrgInput{})
	if err != nil {
		t.Fatal(err)
	}
	if listCalls < 2 {
		t.Fatalf("expected paginated project list, listCalls = %d", listCalls)
	}
	if len(rows) != 1 || rows[0].ID != "t-55" {
		t.Fatalf("rows = %+v, want ticket from proj-55", rows)
	}
}

func TestListTicketsInOrg_ProjectIDMustBelongToOrg(t *testing.T) {
	projectsRepo := &testutil.MockProjectRepository{
		GetOrgIDByProjectIDFn: func(_ context.Context, projectID string) (string, error) {
			if projectID == "proj-other" {
				return "org-2", nil
			}
			return "", fmt.Errorf("not found")
		},
	}
	_, err := ticketcontext.ListTicketsInOrg(context.Background(), ticketcontext.Repos{
		Projects: projectsRepo,
		Log:      output.Discard,
	}, "org-1", ticketcontext.ListTicketsInOrgInput{ProjectID: "proj-other"})
	if err == nil {
		t.Fatal("expected error for project outside organization")
	}
}

func TestListTicketsInOrg_ProjectIDFiltersSingleProject(t *testing.T) {
	var listedProject string
	projectsRepo := &testutil.MockProjectRepository{
		GetOrgIDByProjectIDFn: func(_ context.Context, projectID string) (string, error) {
			if projectID == "proj-1" {
				return "org-1", nil
			}
			return "", fmt.Errorf("not found")
		},
	}
	tickets := &testutil.MockTicketRepository{
		ListByProjectAndStatusesFn: func(_ context.Context, projectID string, _ []ticket.Status) ([]ticket.Ticket, error) {
			listedProject = projectID
			return []ticket.Ticket{{ID: "t-1", Name: "one"}}, nil
		},
	}
	rows, err := ticketcontext.ListTicketsInOrg(context.Background(), ticketcontext.Repos{
		Tickets:  tickets,
		Projects: projectsRepo,
		Log:      output.Discard,
	}, "org-1", ticketcontext.ListTicketsInOrgInput{ProjectID: "proj-1"})
	if err != nil {
		t.Fatal(err)
	}
	if listedProject != "proj-1" {
		t.Fatalf("listed project = %q", listedProject)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d", len(rows))
	}
}
