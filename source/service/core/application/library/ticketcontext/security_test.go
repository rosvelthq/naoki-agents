package ticketcontext

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

type listTicketsRepo struct {
	scopeTickets
	byProject map[string][]ticket.Ticket
}

func (r *listTicketsRepo) ListByProjectAndStatuses(_ context.Context, projectID string, statuses []ticket.Status) ([]ticket.Ticket, error) {
	all := r.byProject[projectID]
	if len(statuses) == 0 {
		return all, nil
	}
	allowed := make(map[ticket.Status]struct{}, len(statuses))
	for _, s := range statuses {
		allowed[s] = struct{}{}
	}
	out := make([]ticket.Ticket, 0, len(all))
	for _, tk := range all {
		if _, ok := allowed[tk.Status]; ok {
			out = append(out, tk)
		}
	}
	return out, nil
}

type listProjectsRepo struct {
	summaries []project.Summary
}

func (r *listProjectsRepo) List(_ context.Context, orgID string, _, _ int) ([]project.Summary, int, error) {
	if orgID != "org-a" {
		return nil, 0, nil
	}
	return r.summaries, len(r.summaries), nil
}

func (*listProjectsRepo) Create(context.Context, project.Project) (string, error) { panic("unused") }
func (*listProjectsRepo) GetByID(context.Context, string, string) (*project.Project, error) {
	panic("unused")
}
func (*listProjectsRepo) GetOrgIDByProjectID(context.Context, string) (string, error) {
	panic("unused")
}
func (*listProjectsRepo) Update(context.Context, string, string, string) error { panic("unused") }
func (*listProjectsRepo) Delete(context.Context, string, string) error         { panic("unused") }

func TestListTickets_ProjectScope(t *testing.T) {
	repos := Repos{
		Tickets: &listTicketsRepo{
			byProject: map[string][]ticket.Ticket{
				"p-a": {{ID: "t-a1", Name: "in project", Status: ticket.StatusToDo, TicketTrackerID: "tt-a"}},
				"p-b": {{ID: "t-b1", Name: "other project", Status: ticket.StatusToDo, TicketTrackerID: "tt-b"}},
			},
		},
		Trackers: &scopeTrackers{byID: map[string]*tickettracker.TicketTracker{
			"tt-a": {ID: "tt-a", OrganizationID: "org-a", ProjectID: "p-a"},
			"tt-b": {ID: "tt-b", OrganizationID: "org-a", ProjectID: "p-b"},
		}},
		Projects: &listProjectsRepo{summaries: []project.Summary{{ID: "p-a"}, {ID: "p-b"}}},
		Log:      output.Discard,
	}
	scope := JobScope{OrganizationID: "org-a", ProjectID: "p-a", PrimaryTicketID: "t-primary"}

	rows, err := ListTickets(context.Background(), repos, scope, ListTicketsInput{Scope: ListScopeProject, Limit: 20})
	if err != nil {
		t.Fatalf("ListTickets: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != "t-a1" {
		t.Fatalf("expected only job project tickets, got %+v", rows)
	}
}

func TestListTickets_OrgScope(t *testing.T) {
	repos := Repos{
		Tickets: &listTicketsRepo{
			byProject: map[string][]ticket.Ticket{
				"p-a": {{ID: "t-a1", Name: "a", Status: ticket.StatusToDo, TicketTrackerID: "tt-a"}},
				"p-b": {{ID: "t-b1", Name: "b", Status: ticket.StatusToDo, TicketTrackerID: "tt-b"}},
			},
		},
		Trackers: &scopeTrackers{byID: map[string]*tickettracker.TicketTracker{
			"tt-a": {ID: "tt-a", OrganizationID: "org-a", ProjectID: "p-a"},
			"tt-b": {ID: "tt-b", OrganizationID: "org-a", ProjectID: "p-b"},
		}},
		Projects: &listProjectsRepo{summaries: []project.Summary{{ID: "p-a"}, {ID: "p-b"}}},
		Log:      output.Discard,
	}
	scope := JobScope{OrganizationID: "org-a", ProjectID: "p-a", PrimaryTicketID: "t-primary"}

	rows, err := ListTickets(context.Background(), repos, scope, ListTicketsInput{Scope: ListScopeOrganization, Limit: 20})
	if err != nil {
		t.Fatalf("ListTickets: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 org tickets, got %d", len(rows))
	}
}

func TestListTickets_NoProject_DefaultsToOrg(t *testing.T) {
	repos := Repos{
		Tickets: &listTicketsRepo{
			byProject: map[string][]ticket.Ticket{
				"p-a": {{ID: "t-a1", Name: "a", Status: ticket.StatusToDo, TicketTrackerID: "tt-a"}},
				"p-b": {{ID: "t-b1", Name: "b", Status: ticket.StatusToDo, TicketTrackerID: "tt-b"}},
			},
		},
		Projects: &listProjectsRepo{summaries: []project.Summary{{ID: "p-a"}, {ID: "p-b"}}},
		Log:      output.Discard,
	}
	scope := JobScope{OrganizationID: "org-a"}

	rows, err := ListTickets(context.Background(), repos, scope, ListTicketsInput{Limit: 20})
	if err != nil {
		t.Fatalf("ListTickets: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected org-wide tickets without default project, got %+v", rows)
	}
}

func TestListTickets_ExplicitProjectScope_RequiresProjectID(t *testing.T) {
	repos := Repos{
		Tickets: &listTicketsRepo{
			byProject: map[string][]ticket.Ticket{
				"p-a": {{ID: "t-a1", Name: "a", Status: ticket.StatusToDo, TicketTrackerID: "tt-a"}},
			},
		},
		Log: output.Discard,
	}
	scope := JobScope{OrganizationID: "org-a"}

	_, err := ListTickets(context.Background(), repos, scope, ListTicketsInput{Scope: ListScopeProject})
	if err == nil || !strings.Contains(err.Error(), "project_id required") {
		t.Fatalf("expected project_id required error, got %v", err)
	}
}

func TestTicketContextFormat_NoProjectDefault_OmitsJobDefaultNote(t *testing.T) {
	out := FormatListTickets([]ListTicketRow{{
		ID:        "t-a1",
		Name:      "a",
		Status:    ticket.StatusToDo,
		ProjectID: "p-a",
	}}, JobScope{OrganizationID: "org-a"})

	if strings.Contains(out, "job default") {
		t.Fatalf("expected no job default note without project default, got:\n%s", out)
	}
}

type threadTickets struct {
	scopeTickets
	threads map[string]*ticket.Thread
}

func (r *threadTickets) GetThreadByID(_ context.Context, id string) (*ticket.Thread, error) {
	return r.threads[id], nil
}

func TestGetThread_CrossOrg(t *testing.T) {
	repos := Repos{
		Tickets: &threadTickets{
			scopeTickets: scopeTickets{byID: map[string]*ticket.Ticket{
				"t-other": {ID: "t-other", TicketTrackerID: "tt-other", Description: "secret-body"},
			}},
			threads: map[string]*ticket.Thread{
				"th-1": {ID: "th-1", TicketID: "t-other", Type: ticket.ThreadDiscussion},
			},
		},
		Trackers: &scopeTrackers{byID: map[string]*tickettracker.TicketTracker{
			"tt-other": {ID: "tt-other", OrganizationID: "org-b", ProjectID: "p-b"},
		}},
		Log: output.Discard,
	}
	scope := JobScope{OrganizationID: "org-a", ProjectID: "p-a", PrimaryTicketID: "t-primary"}

	_, err := GetThread(context.Background(), repos, scope, "th-1", 10)
	if err != ErrInaccessible {
		t.Fatalf("expected ErrInaccessible, got %v", err)
	}
}

func TestLoadTicket_RejectsCrossOrg(t *testing.T) {
	repos := Repos{
		Tickets: &scopeTickets{byID: map[string]*ticket.Ticket{
			"t-other": {ID: "t-other", TicketTrackerID: "tt-other", Description: "secret-body"},
		}},
		Trackers: &scopeTrackers{byID: map[string]*tickettracker.TicketTracker{
			"tt-other": {ID: "tt-other", OrganizationID: "org-b", ProjectID: "p-b"},
		}},
		Log: output.Discard,
	}
	scope := JobScope{OrganizationID: "org-a", ProjectID: "p-a", PrimaryTicketID: "t-primary"}

	_, err := LoadTicket(context.Background(), repos, scope, "t-other")
	if err != ErrInaccessible {
		t.Fatalf("expected ErrInaccessible, got %v", err)
	}
}

func TestListTickets_OrgScopeRespectsLimit(t *testing.T) {
	byProject := make(map[string][]ticket.Ticket)
	summaries := make([]project.Summary, 0, 12)
	for i := 0; i < 12; i++ {
		pid := "p-" + string(rune('a'+i))
		summaries = append(summaries, project.Summary{ID: pid})
		byProject[pid] = []ticket.Ticket{{ID: "t-" + pid, Name: pid, Status: ticket.StatusToDo, TicketTrackerID: "tt-" + pid}}
	}
	repos := Repos{
		Tickets:  &listTicketsRepo{byProject: byProject},
		Trackers: &scopeTrackers{byID: map[string]*tickettracker.TicketTracker{}},
		Projects: &listProjectsRepo{summaries: summaries},
		Log:      output.Discard,
	}
	scope := JobScope{OrganizationID: "org-a", ProjectID: "p-a", PrimaryTicketID: "t-primary"}

	rows, err := ListTickets(context.Background(), repos, scope, ListTicketsInput{Scope: ListScopeOrganization, Limit: 5})
	if err != nil {
		t.Fatalf("ListTickets: %v", err)
	}
	if len(rows) != 5 {
		t.Fatalf("expected cap at limit=5, got %d", len(rows))
	}
}
